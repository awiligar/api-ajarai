package http

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/json"
	"errors"
	"log"
	"math/big"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/awiligar/api-ajarai/internal/config"
	"github.com/awiligar/api-ajarai/internal/db"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	aiVibeVoterCookieName = "ai_vibe_voter"
	aiVibeVoterLifetime   = 365 * 24 * time.Hour
	aiVibeCheckBodyLimit  = 1 << 20
	aiVibeVoteBodyLimit   = 4 << 10
)

var aiVibeCheckFlags = map[string]struct{}{
	"does_not_sound_human":   {},
	"sounds_like_a_template": {},
	"vague_or_generic":       {},
	"too_perfect":            {},
}

var aiVibeCheckChoices = map[string]struct{}{
	"a_much_more_human":     {},
	"a_more_human":          {},
	"a_slightly_more_human": {},
	"no_difference":         {},
	"b_slightly_more_human": {},
	"b_more_human":          {},
	"b_much_more_human":     {},
}

var aiVibeCheckSlugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

type aiVibeCheckHandler struct {
	pool         *pgxpool.Pool
	cookieDomain string
	cookieSecure bool
}

type aiVibeCheckRequest struct {
	Slug       string            `json:"slug"`
	Title      map[string]string `json:"title"`
	Prompt     map[string]string `json:"prompt"`
	ResponseA  map[string]string `json:"response_a"`
	ResponseB  map[string]string `json:"response_b"`
	ModelA     string            `json:"model_a"`
	ModelB     string            `json:"model_b"`
	PseudonymA string            `json:"pseudonym_a"`
	PseudonymB string            `json:"pseudonym_b"`
	ImageURL   *string           `json:"image_url"`
}

type aiVibeCheckAdminResponse struct {
	ID          string            `json:"id"`
	Slug        string            `json:"slug"`
	Title       map[string]string `json:"title"`
	Prompt      map[string]string `json:"prompt"`
	ResponseA   map[string]string `json:"response_a"`
	ResponseB   map[string]string `json:"response_b"`
	ModelA      string            `json:"model_a"`
	ModelB      string            `json:"model_b"`
	PseudonymA  string            `json:"pseudonym_a"`
	PseudonymB  string            `json:"pseudonym_b"`
	ImageURL    *string           `json:"image_url"`
	Status      string            `json:"status"`
	PublishedAt *string           `json:"published_at"`
	CreatedAt   string            `json:"created_at"`
	UpdatedAt   string            `json:"updated_at"`
}

type aiVibeVoteRequest struct {
	Locale string   `json:"locale"`
	Choice string   `json:"choice"`
	FlagsA []string `json:"flags_a"`
	FlagsB []string `json:"flags_b"`
}

type aiVibeCheckResults struct {
	TotalVotes int64             `json:"total_votes"`
	Choices    aiVibeChoiceTally `json:"choices"`
	Flags      aiVibeFlagTallies `json:"flags"`
}

type aiVibeChoiceTally struct {
	AMuchMoreHuman     int64 `json:"a_much_more_human"`
	AMoreHuman         int64 `json:"a_more_human"`
	ASlightlyMoreHuman int64 `json:"a_slightly_more_human"`
	NoDifference       int64 `json:"no_difference"`
	BSlightlyMoreHuman int64 `json:"b_slightly_more_human"`
	BMoreHuman         int64 `json:"b_more_human"`
	BMuchMoreHuman     int64 `json:"b_much_more_human"`
}

type aiVibeFlagTallies struct {
	A map[string]int64 `json:"a"`
	B map[string]int64 `json:"b"`
}

type aiVibePublicResponse struct {
	ID                string             `json:"id"`
	Slug              string             `json:"slug"`
	Locale            string             `json:"locale"`
	Title             string             `json:"title"`
	Prompt            string             `json:"prompt"`
	ResponseA         string             `json:"response_a"`
	ResponseB         string             `json:"response_b"`
	PseudonymA        string             `json:"pseudonym_a"`
	PseudonymB        string             `json:"pseudonym_b"`
	ImageURL          *string            `json:"image_url"`
	SelectionStrategy string             `json:"selection_strategy,omitempty"`
	Results           aiVibeCheckResults `json:"results"`
}

func newAIVibeCheckHandler(pool *pgxpool.Pool, cfg config.Config) *aiVibeCheckHandler {
	return &aiVibeCheckHandler{
		pool:         pool,
		cookieDomain: cfg.CookieDomain,
		cookieSecure: cfg.CookieSecure,
	}
}

func (h *aiVibeCheckHandler) listAdmin(w http.ResponseWriter, r *http.Request) {
	checks, err := db.New(h.pool).ListAIVibeChecks(r.Context())
	if err != nil {
		log.Printf("list AI vibe checks failed: %v", err)
		writeError(w, http.StatusInternalServerError, "ai-vibe-check-list-failed")
		return
	}

	response := make([]aiVibeCheckAdminResponse, 0, len(checks))
	for _, check := range checks {
		item, err := toAIVibeCheckAdminResponse(check)
		if err != nil {
			log.Printf("decode AI vibe check failed: %v", err)
			writeError(w, http.StatusInternalServerError, "ai-vibe-check-list-failed")
			return
		}
		response = append(response, item)
	}
	writeJSON(w, http.StatusOK, "ai-vibe-checks-listed", response)
}

func (h *aiVibeCheckHandler) getAdmin(w http.ResponseWriter, r *http.Request) {
	id, ok := parseAIVibeCheckID(w, r)
	if !ok {
		return
	}
	check, err := db.New(h.pool).GetAIVibeCheck(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "ai-vibe-check-not-found")
		return
	}
	if err != nil {
		log.Printf("get admin AI vibe check failed: %v", err)
		writeError(w, http.StatusInternalServerError, "ai-vibe-check-get-failed")
		return
	}
	response, err := toAIVibeCheckAdminResponse(check)
	if err != nil {
		log.Printf("decode admin AI vibe check failed: %v", err)
		writeError(w, http.StatusInternalServerError, "ai-vibe-check-get-failed")
		return
	}
	writeJSON(w, http.StatusOK, "ai-vibe-check-retrieved", response)
}

func (h *aiVibeCheckHandler) create(w http.ResponseWriter, r *http.Request) {
	var request aiVibeCheckRequest
	if err := decodeJSONLimit(w, r, &request, aiVibeCheckBodyLimit); err != nil {
		writeError(w, http.StatusBadRequest, "invalid-request")
		return
	}
	params, ok := validateAIVibeCheckRequest(w, request)
	if !ok {
		return
	}
	check, err := db.New(h.pool).CreateAIVibeCheck(r.Context(), params)
	if err != nil {
		log.Printf("create AI vibe check failed: %v", err)
		writeError(w, http.StatusInternalServerError, "ai-vibe-check-create-failed")
		return
	}
	response, err := toAIVibeCheckAdminResponse(check)
	if err != nil {
		log.Printf("decode created AI vibe check failed: %v", err)
		writeError(w, http.StatusInternalServerError, "ai-vibe-check-create-failed")
		return
	}
	writeJSON(w, http.StatusCreated, "ai-vibe-check-created", response)
}

func (h *aiVibeCheckHandler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := parseAIVibeCheckID(w, r)
	if !ok {
		return
	}
	patch, ok := decodePatch(w, r, aiVibeCheckBodyLimit,
		map[string]struct{}{
			"slug": {}, "title": {}, "prompt": {}, "response_a": {}, "response_b": {}, "model_a": {}, "model_b": {},
			"pseudonym_a": {}, "pseudonym_b": {}, "image_url": {},
		},
		map[string]struct{}{"image_url": {}},
	)
	if !ok {
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		log.Printf("begin AI vibe check update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "ai-vibe-check-update-failed")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	queries := db.New(tx)
	current, err := queries.GetAIVibeCheckForUpdate(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "ai-vibe-check-not-found")
		return
	}
	if err != nil {
		log.Printf("get AI vibe check before update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "ai-vibe-check-update-failed")
		return
	}
	if current.Status != "draft" {
		writeError(w, http.StatusConflict, "ai-vibe-check-not-draft")
		return
	}
	currentRequest, err := aiVibeCheckToRequest(current)
	if err != nil {
		log.Printf("decode AI vibe check before update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "ai-vibe-check-update-failed")
		return
	}
	request, err := mergeAIVibeCheckPatch(currentRequest, patch)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid-request")
		return
	}
	params, ok := validateAIVibeCheckRequest(w, request)
	if !ok {
		return
	}
	check, err := queries.UpdateAIVibeCheck(r.Context(), db.UpdateAIVibeCheckParams{
		ID: id, Prompt: params.Prompt, ResponseA: params.ResponseA, ResponseB: params.ResponseB,
		ModelA: params.ModelA, ModelB: params.ModelB, PseudonymA: params.PseudonymA, PseudonymB: params.PseudonymB,
		ImageUrl: params.ImageUrl, Slug: params.Slug, Title: params.Title,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusConflict, "ai-vibe-check-not-draft")
		return
	}
	if err != nil {
		log.Printf("update AI vibe check failed: %v", err)
		writeError(w, http.StatusInternalServerError, "ai-vibe-check-update-failed")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		log.Printf("commit AI vibe check update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "ai-vibe-check-update-failed")
		return
	}
	response, err := toAIVibeCheckAdminResponse(check)
	if err != nil {
		log.Printf("decode updated AI vibe check failed: %v", err)
		writeError(w, http.StatusInternalServerError, "ai-vibe-check-update-failed")
		return
	}
	writeJSON(w, http.StatusOK, "ai-vibe-check-updated", response)
}

func (h *aiVibeCheckHandler) publish(w http.ResponseWriter, r *http.Request) {
	id, ok := parseAIVibeCheckID(w, r)
	if !ok {
		return
	}
	check, err := db.New(h.pool).PublishAIVibeCheck(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		_, getErr := db.New(h.pool).GetAIVibeCheck(r.Context(), id)
		if errors.Is(getErr, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "ai-vibe-check-not-found")
			return
		}
		if getErr != nil {
			log.Printf("get AI vibe check after publish miss failed: %v", getErr)
			writeError(w, http.StatusInternalServerError, "ai-vibe-check-publish-failed")
			return
		}
		writeError(w, http.StatusConflict, "ai-vibe-check-not-draft")
		return
	}
	if err != nil {
		log.Printf("publish AI vibe check failed: %v", err)
		writeError(w, http.StatusInternalServerError, "ai-vibe-check-publish-failed")
		return
	}
	response, err := toAIVibeCheckAdminResponse(check)
	if err != nil {
		log.Printf("decode published AI vibe check failed: %v", err)
		writeError(w, http.StatusInternalServerError, "ai-vibe-check-publish-failed")
		return
	}
	writeJSON(w, http.StatusOK, "ai-vibe-check-published", response)
}

func (h *aiVibeCheckHandler) hide(w http.ResponseWriter, r *http.Request) {
	id, ok := parseAIVibeCheckID(w, r)
	if !ok {
		return
	}
	rows, err := db.New(h.pool).HideAIVibeCheck(r.Context(), id)
	if err != nil {
		log.Printf("hide AI vibe check failed: %v", err)
		writeError(w, http.StatusInternalServerError, "ai-vibe-check-hide-failed")
		return
	}
	if rows == 0 {
		_, err := db.New(h.pool).GetAIVibeCheck(r.Context(), id)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "ai-vibe-check-not-found")
			return
		}
		if err != nil {
			log.Printf("get AI vibe check after hide miss failed: %v", err)
			writeError(w, http.StatusInternalServerError, "ai-vibe-check-hide-failed")
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *aiVibeCheckHandler) getPublic(w http.ResponseWriter, r *http.Request) {
	id, ok := parseAIVibeCheckID(w, r)
	if !ok {
		return
	}
	locale, ok := aiVibeLocaleFromQuery(w, r)
	if !ok {
		return
	}

	queries := db.New(h.pool)
	response, err := h.publicResponse(r, queries, id, locale)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "ai-vibe-check-not-found")
		return
	}
	if err != nil {
		log.Printf("get public AI vibe check failed: %v", err)
		writeError(w, http.StatusInternalServerError, "ai-vibe-check-get-failed")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, "ai-vibe-check-retrieved", response)
}

func (h *aiVibeCheckHandler) resolvePublic(w http.ResponseWriter, r *http.Request) {
	locale, ok := aiVibeLocaleFromQuery(w, r)
	if !ok {
		return
	}
	selection := strings.TrimSpace(r.URL.Query().Get("selection"))
	if selection != "random" && selection != "least_voted" && selection != "mixed" {
		writeError(w, http.StatusBadRequest, "invalid-selection")
		return
	}

	queries := db.New(h.pool)
	rows, err := queries.ListAIVibeChecksForSelection(r.Context(), locale)
	if err != nil {
		log.Printf("list AI vibe checks for selection failed: %v", err)
		writeError(w, http.StatusInternalServerError, "ai-vibe-check-resolve-failed")
		return
	}
	id, strategy, err := selectAIVibeCheck(rows, selection, randomIndex)
	if errors.Is(err, errNoAIVibeChecks) {
		writeError(w, http.StatusNotFound, "ai-vibe-check-not-found")
		return
	}
	if err != nil {
		log.Printf("select AI vibe check failed: %v", err)
		writeError(w, http.StatusInternalServerError, "ai-vibe-check-resolve-failed")
		return
	}
	response, err := h.publicResponse(r, queries, id, locale)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "ai-vibe-check-not-found")
		return
	}
	if err != nil {
		log.Printf("resolve public AI vibe check failed: %v", err)
		writeError(w, http.StatusInternalServerError, "ai-vibe-check-resolve-failed")
		return
	}
	response.SelectionStrategy = strategy
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, "ai-vibe-check-resolved", response)
}

func (h *aiVibeCheckHandler) publicResponse(r *http.Request, queries *db.Queries, id pgtype.UUID, locale string) (aiVibePublicResponse, error) {
	check, err := queries.GetPublicAIVibeCheck(r.Context(), id)
	if err != nil {
		return aiVibePublicResponse{}, err
	}
	title, prompt, responseA, responseB, err := localizedAIVibeCheckContent(check.Title, check.Prompt, check.ResponseA, check.ResponseB, locale)
	if err != nil {
		return aiVibePublicResponse{}, err
	}
	results, err := getAIVibeCheckResults(r, queries, id, locale)
	if err != nil {
		return aiVibePublicResponse{}, err
	}
	return aiVibePublicResponse{
		ID: id.String(), Slug: check.Slug, Locale: locale, Title: title, Prompt: prompt, ResponseA: responseA, ResponseB: responseB,
		PseudonymA: check.PseudonymA, PseudonymB: check.PseudonymB, ImageURL: textPointer(check.ImageUrl), Results: results,
	}, nil
}

func (h *aiVibeCheckHandler) vote(w http.ResponseWriter, r *http.Request) {
	id, ok := parseAIVibeCheckID(w, r)
	if !ok {
		return
	}
	if !isJSONContentType(r.Header.Get("Content-Type")) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported-content-type")
		return
	}
	var request aiVibeVoteRequest
	if err := decodeJSONLimit(w, r, &request, aiVibeVoteBodyLimit); err != nil {
		writeError(w, http.StatusBadRequest, "invalid-request")
		return
	}
	request.Locale = strings.TrimSpace(request.Locale)
	request.Choice = strings.TrimSpace(request.Choice)
	if !validAIVibeLocale(request.Locale) {
		writeError(w, http.StatusBadRequest, "invalid-locale")
		return
	}
	if !validAIVibeCheckChoice(request.Choice) {
		writeError(w, http.StatusBadRequest, "invalid-choice")
		return
	}
	flagsA, ok := validateAIVibeFlags(request.FlagsA)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid-flags-a")
		return
	}
	flagsB, ok := validateAIVibeFlags(request.FlagsB)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid-flags-b")
		return
	}

	queries := db.New(h.pool)
	if _, err := queries.GetPublicAIVibeCheck(r.Context(), id); errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "ai-vibe-check-not-found")
		return
	} else if err != nil {
		log.Printf("check published AI vibe check before vote failed: %v", err)
		writeError(w, http.StatusInternalServerError, "ai-vibe-check-vote-failed")
		return
	}

	token, fromCookie := aiVibeVoterToken(r)
	if !fromCookie {
		var err error
		token, _, err = newToken()
		if err != nil {
			log.Printf("generate AI vibe voter token failed: %v", err)
			writeError(w, http.StatusInternalServerError, "ai-vibe-check-vote-failed")
			return
		}
	}
	if err := queries.UpsertAIVibeCheckVote(r.Context(), db.UpsertAIVibeCheckVoteParams{
		CheckID: id, Locale: request.Locale, VoterHash: hashToken(token), Choice: request.Choice,
		FlagsA: flagsA, FlagsB: flagsB,
	}); err != nil {
		log.Printf("save AI vibe check vote failed: %v", err)
		writeError(w, http.StatusInternalServerError, "ai-vibe-check-vote-failed")
		return
	}
	if !fromCookie {
		h.setVoterCookie(w, token)
	}
	results, err := getAIVibeCheckResults(r, queries, id, request.Locale)
	if err != nil {
		log.Printf("get AI vibe check results after vote failed: %v", err)
		writeError(w, http.StatusInternalServerError, "ai-vibe-check-results-failed")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, "ai-vibe-check-vote-saved", results)
}

func isJSONContentType(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	return err == nil && mediaType == "application/json"
}

func (h *aiVibeCheckHandler) setVoterCookie(w http.ResponseWriter, token string) {
	sameSite := http.SameSiteLaxMode
	if h.cookieSecure {
		sameSite = http.SameSiteNoneMode
	}
	http.SetCookie(w, &http.Cookie{
		Name:     aiVibeVoterCookieName,
		Value:    token,
		Path:     "/v1/ai-vibe-checks",
		Domain:   h.cookieDomain,
		Expires:  time.Now().Add(aiVibeVoterLifetime),
		MaxAge:   int(aiVibeVoterLifetime.Seconds()),
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: sameSite,
	})
}

func aiVibeVoterToken(r *http.Request) (string, bool) {
	cookie, err := r.Cookie(aiVibeVoterCookieName)
	if err != nil || !validToken(cookie.Value) {
		return "", false
	}
	return cookie.Value, true
}

func parseAIVibeCheckID(w http.ResponseWriter, r *http.Request) (pgtype.UUID, bool) {
	var id pgtype.UUID
	if err := id.Scan(chi.URLParam(r, "checkID")); err != nil {
		writeError(w, http.StatusBadRequest, "invalid-ai-vibe-check-id")
		return pgtype.UUID{}, false
	}
	return id, true
}

func validateAIVibeCheckRequest(w http.ResponseWriter, request aiVibeCheckRequest) (db.CreateAIVibeCheckParams, bool) {
	request.Slug = strings.TrimSpace(request.Slug)
	request.ModelA = strings.TrimSpace(request.ModelA)
	request.ModelB = strings.TrimSpace(request.ModelB)
	request.PseudonymA = strings.TrimSpace(request.PseudonymA)
	request.PseudonymB = strings.TrimSpace(request.PseudonymB)
	request.ImageURL = cleanOptionalText(request.ImageURL)
	if len(request.Slug) == 0 || len(request.Slug) > 120 || !aiVibeCheckSlugPattern.MatchString(request.Slug) {
		writeError(w, http.StatusBadRequest, "invalid-slug")
		return db.CreateAIVibeCheckParams{}, false
	}
	if !validAIVibeCheckI18n(request.Title, 200) {
		writeError(w, http.StatusBadRequest, "invalid-title")
		return db.CreateAIVibeCheckParams{}, false
	}
	if request.ImageURL != nil && !validAIVibeCheckImageURL(*request.ImageURL) {
		writeError(w, http.StatusBadRequest, "invalid-image-url")
		return db.CreateAIVibeCheckParams{}, false
	}
	if !validAIVibeCheckI18n(request.Prompt, 10000) {
		writeError(w, http.StatusBadRequest, "invalid-prompt")
		return db.CreateAIVibeCheckParams{}, false
	}
	if !validAIVibeCheckI18n(request.ResponseA, 20000) {
		writeError(w, http.StatusBadRequest, "invalid-response-a")
		return db.CreateAIVibeCheckParams{}, false
	}
	if !validAIVibeCheckI18n(request.ResponseB, 20000) {
		writeError(w, http.StatusBadRequest, "invalid-response-b")
		return db.CreateAIVibeCheckParams{}, false
	}
	if len(request.ModelA) == 0 || len(request.ModelA) > 120 {
		writeError(w, http.StatusBadRequest, "invalid-model-a")
		return db.CreateAIVibeCheckParams{}, false
	}
	if len(request.ModelB) == 0 || len(request.ModelB) > 120 {
		writeError(w, http.StatusBadRequest, "invalid-model-b")
		return db.CreateAIVibeCheckParams{}, false
	}
	if len(request.PseudonymA) == 0 || len(request.PseudonymA) > 120 {
		writeError(w, http.StatusBadRequest, "invalid-pseudonym-a")
		return db.CreateAIVibeCheckParams{}, false
	}
	if len(request.PseudonymB) == 0 || len(request.PseudonymB) > 120 {
		writeError(w, http.StatusBadRequest, "invalid-pseudonym-b")
		return db.CreateAIVibeCheckParams{}, false
	}
	if strings.EqualFold(request.PseudonymA, request.PseudonymB) {
		writeError(w, http.StatusBadRequest, "duplicate-pseudonyms")
		return db.CreateAIVibeCheckParams{}, false
	}
	title, _ := json.Marshal(request.Title)
	prompt, _ := json.Marshal(request.Prompt)
	responseA, _ := json.Marshal(request.ResponseA)
	responseB, _ := json.Marshal(request.ResponseB)
	return db.CreateAIVibeCheckParams{
		Slug: request.Slug, Title: title, Prompt: prompt, ResponseA: responseA, ResponseB: responseB, ModelA: request.ModelA, ModelB: request.ModelB,
		PseudonymA: request.PseudonymA, PseudonymB: request.PseudonymB,
		ImageUrl: textValue(request.ImageURL),
	}, true
}

func validAIVibeCheckImageURL(value string) bool {
	if len(value) > 2048 {
		return false
	}
	parsed, err := url.ParseRequestURI(value)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}

func validAIVibeCheckI18n(value map[string]string, maxBytes int) bool {
	if len(value) != 2 || !validI18n(value) {
		return false
	}
	return len(value["id-ID"]) <= maxBytes && len(value["en-US"]) <= maxBytes
}

func mergeAIVibeCheckPatch(current aiVibeCheckRequest, patch map[string]json.RawMessage) (aiVibeCheckRequest, error) {
	merged, err := mergePatch(current, patch)
	if err != nil {
		return aiVibeCheckRequest{}, err
	}
	var request aiVibeCheckRequest
	if err := json.Unmarshal(merged, &request); err != nil {
		return aiVibeCheckRequest{}, err
	}
	return request, nil
}

func validateAIVibeFlags(flags []string) ([]string, bool) {
	seen := make(map[string]struct{}, len(flags))
	for _, flag := range flags {
		if _, ok := aiVibeCheckFlags[flag]; !ok {
			return nil, false
		}
		if _, ok := seen[flag]; ok {
			return nil, false
		}
		seen[flag] = struct{}{}
	}
	if flags == nil {
		return []string{}, true
	}
	return flags, true
}

func validAIVibeCheckChoice(choice string) bool {
	_, ok := aiVibeCheckChoices[choice]
	return ok
}

func validAIVibeLocale(locale string) bool {
	return locale == "id-ID" || locale == "en-US"
}

func aiVibeLocaleFromQuery(w http.ResponseWriter, r *http.Request) (string, bool) {
	locale := r.URL.Query().Get("locale")
	if locale == "" {
		locale = "id-ID"
	}
	if !validAIVibeLocale(locale) {
		writeError(w, http.StatusBadRequest, "invalid-locale")
		return "", false
	}
	return locale, true
}

var errNoAIVibeChecks = errors.New("no published AI vibe checks")

func selectAIVibeCheck(rows []db.ListAIVibeChecksForSelectionRow, selection string, chooseIndex func(int) (int, error)) (pgtype.UUID, string, error) {
	if len(rows) == 0 {
		return pgtype.UUID{}, "", errNoAIVibeChecks
	}
	strategy := selection
	if strategy == "mixed" {
		index, err := chooseIndex(2)
		if err != nil {
			return pgtype.UUID{}, "", err
		}
		if index == 0 {
			strategy = "random"
		} else {
			strategy = "least_voted"
		}
	}

	eligible := make([]int, 0, len(rows))
	if strategy == "random" {
		for i := range rows {
			eligible = append(eligible, i)
		}
	} else if strategy == "least_voted" {
		minVotes := rows[0].VoteCount
		eligible = append(eligible, 0)
		for i := 1; i < len(rows); i++ {
			switch {
			case rows[i].VoteCount < minVotes:
				minVotes = rows[i].VoteCount
				eligible = eligible[:0]
				eligible = append(eligible, i)
			case rows[i].VoteCount == minVotes:
				eligible = append(eligible, i)
			}
		}
	} else {
		return pgtype.UUID{}, "", errors.New("invalid AI vibe check selection")
	}

	pick, err := chooseIndex(len(eligible))
	if err != nil {
		return pgtype.UUID{}, "", err
	}
	if pick < 0 || pick >= len(eligible) {
		return pgtype.UUID{}, "", errors.New("random index outside candidate range")
	}
	return rows[eligible[pick]].ID, strategy, nil
}

func randomIndex(length int) (int, error) {
	if length < 1 {
		return 0, errors.New("random index requires a positive length")
	}
	value, err := cryptorand.Int(cryptorand.Reader, big.NewInt(int64(length)))
	if err != nil {
		return 0, err
	}
	return int(value.Int64()), nil
}

var errInvalidAIVibeCheckBlock = errors.New("invalid AI vibe check block")

func validateAIVibeCheckBlockReferences(ctx context.Context, queries db.Querier, articleStatus string, rawBlocks []byte) error {
	var blocks []map[string]any
	if err := json.Unmarshal(rawBlocks, &blocks); err != nil {
		return err
	}
	for _, block := range blocks {
		blockType, _ := block["type"].(string)
		if blockType != "ai_vibe_check" {
			continue
		}
		checkIDValue, hasCheckID := block["check_id"]
		selectionValue, hasSelection := block["selection"]
		if hasCheckID == hasSelection {
			return errInvalidAIVibeCheckBlock
		}
		if hasSelection {
			selection, ok := selectionValue.(string)
			if !ok || (selection != "random" && selection != "least_voted" && selection != "mixed") {
				return errInvalidAIVibeCheckBlock
			}
			continue
		}
		checkID, ok := checkIDValue.(string)
		if !ok {
			return errInvalidAIVibeCheckBlock
		}
		var id pgtype.UUID
		if err := id.Scan(strings.TrimSpace(checkID)); err != nil {
			return errInvalidAIVibeCheckBlock
		}
		check, err := queries.GetAIVibeCheck(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errInvalidAIVibeCheckBlock
		} else if err != nil {
			return err
		}
		if articleStatus == "published" && check.Status != "published" {
			return errInvalidAIVibeCheckBlock
		}
	}
	return nil
}

func validateArticleAIVibeCheckBlocks(w http.ResponseWriter, r *http.Request, queries db.Querier, kind, status string, blocks []byte) bool {
	if kind != "academy" {
		return true
	}
	if err := validateAIVibeCheckBlockReferences(r.Context(), queries, status, blocks); errors.Is(err, errInvalidAIVibeCheckBlock) {
		writeError(w, http.StatusBadRequest, "invalid-ai-vibe-check-block")
		return false
	} else if err != nil {
		log.Printf("validate AI vibe check article blocks failed: %v", err)
		writeError(w, http.StatusInternalServerError, "article-validation-failed")
		return false
	}
	return true
}

func toAIVibeCheckAdminResponse(check db.AiVibeCheck) (aiVibeCheckAdminResponse, error) {
	request, err := aiVibeCheckToRequest(check)
	if err != nil {
		return aiVibeCheckAdminResponse{}, err
	}
	var publishedAt *string
	if check.PublishedAt.Valid {
		value := check.PublishedAt.Time.UTC().Format(time.RFC3339)
		publishedAt = &value
	}
	return aiVibeCheckAdminResponse{
		ID: check.ID.String(), Slug: request.Slug, Title: request.Title, Prompt: request.Prompt, ResponseA: request.ResponseA, ResponseB: request.ResponseB,
		ModelA: request.ModelA, ModelB: request.ModelB, PseudonymA: request.PseudonymA, PseudonymB: request.PseudonymB,
		ImageURL: request.ImageURL, Status: check.Status, PublishedAt: publishedAt,
		CreatedAt: check.CreatedAt.Time.UTC().Format(time.RFC3339),
		UpdatedAt: check.UpdatedAt.Time.UTC().Format(time.RFC3339),
	}, nil
}

func aiVibeCheckToRequest(check db.AiVibeCheck) (aiVibeCheckRequest, error) {
	var title, prompt, responseA, responseB map[string]string
	if err := json.Unmarshal(check.Title, &title); err != nil {
		return aiVibeCheckRequest{}, err
	}
	if err := json.Unmarshal(check.Prompt, &prompt); err != nil {
		return aiVibeCheckRequest{}, err
	}
	if err := json.Unmarshal(check.ResponseA, &responseA); err != nil {
		return aiVibeCheckRequest{}, err
	}
	if err := json.Unmarshal(check.ResponseB, &responseB); err != nil {
		return aiVibeCheckRequest{}, err
	}
	return aiVibeCheckRequest{
		Slug: check.Slug, Title: title, Prompt: prompt, ResponseA: responseA, ResponseB: responseB, ModelA: check.ModelA, ModelB: check.ModelB,
		PseudonymA: check.PseudonymA, PseudonymB: check.PseudonymB,
		ImageURL: textPointer(check.ImageUrl),
	}, nil
}

func localizedAIVibeCheckContent(titleJSON, promptJSON, responseAJSON, responseBJSON []byte, locale string) (string, string, string, string, error) {
	var title, prompt, responseA, responseB map[string]string
	if err := json.Unmarshal(titleJSON, &title); err != nil {
		return "", "", "", "", err
	}
	if err := json.Unmarshal(promptJSON, &prompt); err != nil {
		return "", "", "", "", err
	}
	if err := json.Unmarshal(responseAJSON, &responseA); err != nil {
		return "", "", "", "", err
	}
	if err := json.Unmarshal(responseBJSON, &responseB); err != nil {
		return "", "", "", "", err
	}
	return title[locale], prompt[locale], responseA[locale], responseB[locale], nil
}

func getAIVibeCheckResults(r *http.Request, queries *db.Queries, id pgtype.UUID, locale string) (aiVibeCheckResults, error) {
	row, err := queries.GetAIVibeCheckResults(r.Context(), db.GetAIVibeCheckResultsParams{CheckID: id, Locale: locale})
	if err != nil {
		return aiVibeCheckResults{}, err
	}
	return aiVibeCheckResults{
		TotalVotes: row.TotalVotes,
		Choices: aiVibeChoiceTally{
			AMuchMoreHuman: row.VotesAMuchMoreHuman, AMoreHuman: row.VotesAMoreHuman, ASlightlyMoreHuman: row.VotesASlightlyMoreHuman,
			NoDifference: row.VotesNoDifference, BSlightlyMoreHuman: row.VotesBSlightlyMoreHuman,
			BMoreHuman: row.VotesBMoreHuman, BMuchMoreHuman: row.VotesBMuchMoreHuman,
		},
		Flags: aiVibeFlagTallies{
			A: map[string]int64{
				"does_not_sound_human":   row.ADoesNotSoundHuman,
				"sounds_like_a_template": row.ASoundsLikeATemplate,
				"vague_or_generic":       row.AVagueOrGeneric,
				"too_perfect":            row.ATooPerfect,
			},
			B: map[string]int64{
				"does_not_sound_human":   row.BDoesNotSoundHuman,
				"sounds_like_a_template": row.BSoundsLikeATemplate,
				"vague_or_generic":       row.BVagueOrGeneric,
				"too_perfect":            row.BTooPerfect,
			},
		},
	}, nil
}
