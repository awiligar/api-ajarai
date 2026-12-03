package http

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/awiligar/api-ajarai/internal/config"
	"github.com/awiligar/api-ajarai/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	magicLinkLifetime      = 15 * time.Minute
	sessionLifetime        = 30 * 24 * time.Hour
	sessionCookieName      = "session"
	maxMagicLinksPerWindow = 5
)

type MagicLinkSender interface {
	SendMagicLink(ctx context.Context, recipient, link string) error
}

type authHandler struct {
	pool   *pgxpool.Pool
	cfg    config.Config
	sender MagicLinkSender
}

func newAuthHandler(pool *pgxpool.Pool, cfg config.Config, sender MagicLinkSender) *authHandler {
	return &authHandler{pool: pool, cfg: cfg, sender: sender}
}

func (h *authHandler) requestMagicLink(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Email  string `json:"email"`
		Client string `json:"client"`
	}
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	frontendURL, ok := h.frontendURL(request.Client)
	if !ok {
		writeError(w, http.StatusBadRequest, "client must be site or dashboard")
		return
	}

	email := strings.ToLower(strings.TrimSpace(request.Email))
	if len(email) > 254 {
		writeError(w, http.StatusBadRequest, "valid email is required")
		return
	}
	parsedEmail, err := mail.ParseAddress(email)
	if err != nil || parsedEmail.Address != email {
		writeError(w, http.StatusBadRequest, "valid email is required")
		return
	}

	queries := db.New(h.pool)
	recentMagicLinks, err := queries.CountRecentMagicLinks(r.Context(), email)
	if err != nil {
		log.Printf("count recent magic links failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not process sign-in request")
		return
	}
	if recentMagicLinks >= maxMagicLinksPerWindow {
		writeJSON(w, http.StatusAccepted, map[string]string{
			"message": "If the address can receive email, a sign-in link will be sent.",
		})
		return
	}

	token, tokenHash, err := newToken()
	if err != nil {
		log.Printf("generate magic-link token failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not process sign-in request")
		return
	}

	expiresAt := time.Now().Add(magicLinkLifetime)
	_, err = queries.CreateMagicLink(r.Context(), db.CreateMagicLinkParams{
		Email:     email,
		TokenHash: tokenHash,
		ExpiresAt: pgtype.Timestamptz{Time: expiresAt, Valid: true},
	})
	if err != nil {
		log.Printf("create magic link failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not process sign-in request")
		return
	}

	link, err := magicLinkURL(token, frontendURL)
	if err != nil {
		log.Printf("build magic-link URL failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not process sign-in request")
		return
	}
	if err := h.sender.SendMagicLink(r.Context(), email, link); err != nil {
		log.Printf("send magic-link email failed: %v", err)
	}

	writeJSON(w, http.StatusAccepted, map[string]string{
		"message": "If the address can receive email, a sign-in link will be sent.",
	})
}

func (h *authHandler) verifyMagicLink(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Token        string `json:"token"`
		ResponseMode string `json:"response_mode"`
	}
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if request.ResponseMode != "" && request.ResponseMode != "cookie" && request.ResponseMode != "bearer" {
		writeError(w, http.StatusBadRequest, "invalid response mode")
		return
	}
	if !validToken(request.Token) {
		writeError(w, http.StatusUnauthorized, "invalid or expired sign-in link")
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		log.Printf("begin magic-link transaction failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not complete sign-in")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	queries := db.New(tx)
	userID, err := queries.ConsumeMagicLink(r.Context(), hashToken(request.Token))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusUnauthorized, "invalid or expired sign-in link")
		return
	}
	if err != nil {
		log.Printf("consume magic link failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not complete sign-in")
		return
	}

	sessionToken, sessionHash, err := newToken()
	if err != nil {
		log.Printf("generate session token failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not complete sign-in")
		return
	}
	sessionExpiresAt := time.Now().Add(sessionLifetime)
	if _, err := queries.CreateSession(r.Context(), db.CreateSessionParams{
		UserID:    userID,
		TokenHash: sessionHash,
		ExpiresAt: pgtype.Timestamptz{Time: sessionExpiresAt, Valid: true},
	}); err != nil {
		log.Printf("create session failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not complete sign-in")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		log.Printf("commit sign-in transaction failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not complete sign-in")
		return
	}

	if request.ResponseMode == "bearer" {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]string{
			"session_token": sessionToken,
			"token_type":    "Bearer",
			"expires_at":    sessionExpiresAt.UTC().Format(time.RFC3339),
		})
		return
	}

	h.setSessionCookie(w, sessionToken, sessionExpiresAt)
	writeJSON(w, http.StatusOK, map[string]string{"message": "signed in"})
}

func (h *authHandler) currentUser(w http.ResponseWriter, r *http.Request) {
	sessionToken, fromCookie := sessionTokenFromRequest(r)
	if !validToken(sessionToken) {
		writeError(w, http.StatusUnauthorized, "not signed in")
		return
	}

	user, err := db.New(h.pool).GetUserBySessionTokenHash(r.Context(), hashToken(sessionToken))
	if errors.Is(err, pgx.ErrNoRows) {
		if fromCookie {
			h.clearSessionCookie(w)
		}
		writeError(w, http.StatusUnauthorized, "not signed in")
		return
	}
	if err != nil {
		log.Printf("get current user failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not get current user")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"id":      user.ID.String(),
		"email":   user.Email,
		"role":    user.Role,
		"is_plus": user.IsPlus,
	})
}

func (h *authHandler) logout(w http.ResponseWriter, r *http.Request) {
	sessionToken, _ := sessionTokenFromRequest(r)
	if validToken(sessionToken) {
		if err := db.New(h.pool).DeleteSessionByTokenHash(r.Context(), hashToken(sessionToken)); err != nil {
			log.Printf("delete session failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not sign out")
			return
		}
	}

	h.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *authHandler) frontendURL(client string) (string, bool) {
	switch client {
	case "", "site":
		return h.cfg.FrontendURL, true
	case "dashboard":
		return h.cfg.FrontendDashboardURL, true
	default:
		return "", false
	}
}

func magicLinkURL(token, frontendURL string) (string, error) {
	link, err := url.Parse(frontendURL)
	if err != nil {
		return "", err
	}
	link.Path = strings.TrimRight(link.Path, "/") + "/auth/verify"
	query := link.Query()
	query.Set("token", token)
	link.RawQuery = query.Encode()
	return link.String(), nil
}

func sessionTokenFromRequest(r *http.Request) (string, bool) {
	if authorization := r.Header.Get("Authorization"); authorization != "" {
		fields := strings.Fields(authorization)
		if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") || !validToken(fields[1]) {
			return "", false
		}
		return fields[1], false
	}

	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return "", false
	}
	return cookie.Value, true
}

func (h *authHandler) setSessionCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	sameSite := http.SameSiteLaxMode
	if h.cfg.CookieSecure {
		sameSite = http.SameSiteNoneMode
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		Domain:   h.cfg.CookieDomain,
		Expires:  expiresAt,
		MaxAge:   int(time.Until(expiresAt).Seconds()),
		HttpOnly: true,
		Secure:   h.cfg.CookieSecure,
		SameSite: sameSite,
	})
}

func (h *authHandler) clearSessionCookie(w http.ResponseWriter) {
	sameSite := http.SameSiteLaxMode
	if h.cfg.CookieSecure {
		sameSite = http.SameSiteNoneMode
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		Domain:   h.cfg.CookieDomain,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.cfg.CookieSecure,
		SameSite: sameSite,
	})
}

func newToken() (string, string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", "", err
	}
	token := base64.RawURLEncoding.EncodeToString(bytes)
	return token, hashToken(token), nil
}

func validToken(token string) bool {
	bytes, err := base64.RawURLEncoding.DecodeString(token)
	return err == nil && len(bytes) == 32
}

func hashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	return decodeJSONLimit(w, r, destination, 4<<10)
}

func decodeJSONLimit(w http.ResponseWriter, r *http.Request, destination any, maxBytes int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("request must contain one JSON value")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
