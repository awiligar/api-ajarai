package http

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strings"

	"github.com/awiligar/api-ajarai/internal/db"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type platformHandler struct {
	pool *pgxpool.Pool
}

type platformRequest struct {
	Slug          string            `json:"slug"`
	Name          string            `json:"name"`
	LogoURL       *string           `json:"logo_url"`
	WebsiteURL    string            `json:"website_url"`
	ReferralURL   *string           `json:"referral_url"`
	Tagline       map[string]string `json:"tagline"`
	Description   map[string]string `json:"description"`
	WorkTypes     []string          `json:"work_types"`
	AvailableInID *bool             `json:"available_in_id"`
	Status        string            `json:"status"`
	IsFeatured    bool              `json:"is_featured"`
	SortOrder     int32             `json:"sort_order"`
}

type platformResponse struct {
	ID            string            `json:"id"`
	Slug          string            `json:"slug"`
	Name          string            `json:"name"`
	LogoURL       *string           `json:"logo_url"`
	WebsiteURL    string            `json:"website_url"`
	ReferralURL   *string           `json:"referral_url"`
	Tagline       map[string]string `json:"tagline"`
	Description   map[string]string `json:"description"`
	WorkTypes     []string          `json:"work_types"`
	AvailableInID *bool             `json:"available_in_id"`
	Status        string            `json:"status"`
	IsFeatured    bool              `json:"is_featured"`
	SortOrder     int32             `json:"sort_order"`
	CreatedAt     string            `json:"created_at"`
	UpdatedAt     string            `json:"updated_at"`
}

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

func newPlatformHandler(pool *pgxpool.Pool) *platformHandler {
	return &platformHandler{pool: pool}
}

func requireAdmin(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sessionToken, _ := sessionTokenFromRequest(r)
			if !validToken(sessionToken) {
				writeError(w, http.StatusUnauthorized, "not signed in")
				return
			}

			user, err := db.New(pool).GetUserBySessionTokenHash(r.Context(), hashToken(sessionToken))
			if errors.Is(err, pgx.ErrNoRows) {
				writeError(w, http.StatusUnauthorized, "not signed in")
				return
			}
			if err != nil {
				log.Printf("get admin user failed: %v", err)
				writeError(w, http.StatusInternalServerError, "could not authorize request")
				return
			}
			if user.Role != "admin" {
				writeError(w, http.StatusForbidden, "admin role required")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func (h *platformHandler) list(w http.ResponseWriter, r *http.Request) {
	platforms, err := db.New(h.pool).ListPlatforms(r.Context())
	if err != nil {
		log.Printf("list platforms failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not list platforms")
		return
	}

	response := make([]platformResponse, 0, len(platforms))
	for _, platform := range platforms {
		response = append(response, toPlatformResponse(platform))
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *platformHandler) get(w http.ResponseWriter, r *http.Request) {
	platform, err := db.New(h.pool).GetPlatformBySlug(r.Context(), chi.URLParam(r, "slug"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "platform not found")
		return
	}
	if err != nil {
		log.Printf("get platform failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not get platform")
		return
	}
	writeJSON(w, http.StatusOK, toPlatformResponse(platform))
}

func (h *platformHandler) create(w http.ResponseWriter, r *http.Request) {
	var request platformRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	params, ok := validatePlatformRequest(w, request)
	if !ok {
		return
	}

	platform, err := db.New(h.pool).CreatePlatform(r.Context(), params)
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "platform slug already exists")
		return
	}
	if err != nil {
		log.Printf("create platform failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not create platform")
		return
	}
	writeJSON(w, http.StatusCreated, toPlatformResponse(platform))
}

func (h *platformHandler) update(w http.ResponseWriter, r *http.Request) {
	oldSlug := chi.URLParam(r, "slug")
	if _, err := db.New(h.pool).GetPlatformBySlug(r.Context(), oldSlug); errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "platform not found")
		return
	} else if err != nil {
		log.Printf("get platform before update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update platform")
		return
	}

	var request platformRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	params, ok := validatePlatformRequest(w, request)
	if !ok {
		return
	}

	platform, err := db.New(h.pool).UpdatePlatform(r.Context(), db.UpdatePlatformParams{
		Slug:          oldSlug,
		Slug_2:        params.Slug,
		Name:          params.Name,
		LogoUrl:       params.LogoUrl,
		WebsiteUrl:    params.WebsiteUrl,
		ReferralUrl:   params.ReferralUrl,
		Tagline:       params.Tagline,
		Description:   params.Description,
		WorkTypes:     params.WorkTypes,
		AvailableInID: params.AvailableInID,
		Status:        params.Status,
		IsFeatured:    params.IsFeatured,
		SortOrder:     params.SortOrder,
	})
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "platform slug already exists")
		return
	}
	if err != nil {
		log.Printf("update platform failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update platform")
		return
	}
	writeJSON(w, http.StatusOK, toPlatformResponse(platform))
}

func (h *platformHandler) delete(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if _, err := db.New(h.pool).GetPlatformBySlug(r.Context(), slug); errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "platform not found")
		return
	} else if err != nil {
		log.Printf("get platform before delete failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not delete platform")
		return
	}

	if err := db.New(h.pool).DeletePlatform(r.Context(), slug); err != nil {
		log.Printf("delete platform failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not delete platform")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func validatePlatformRequest(w http.ResponseWriter, request platformRequest) (db.CreatePlatformParams, bool) {
	request.Slug = strings.ToLower(strings.TrimSpace(request.Slug))
	request.Name = strings.TrimSpace(request.Name)
	request.Status = strings.ToLower(strings.TrimSpace(request.Status))
	if request.Status == "" {
		request.Status = "draft"
	}

	if !slugPattern.MatchString(request.Slug) {
		writeError(w, http.StatusBadRequest, "invalid slug")
		return db.CreatePlatformParams{}, false
	}
	if request.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return db.CreatePlatformParams{}, false
	}
	if strings.TrimSpace(request.WebsiteURL) == "" {
		writeError(w, http.StatusBadRequest, "website_url is required")
		return db.CreatePlatformParams{}, false
	}
	if !validI18n(request.Tagline) {
		writeError(w, http.StatusBadRequest, "tagline must contain id and en")
		return db.CreatePlatformParams{}, false
	}
	if !validI18n(request.Description) {
		writeError(w, http.StatusBadRequest, "description must contain id and en")
		return db.CreatePlatformParams{}, false
	}
	if request.Status != "draft" && request.Status != "active" && request.Status != "hidden" {
		writeError(w, http.StatusBadRequest, "status must be draft, active, or hidden")
		return db.CreatePlatformParams{}, false
	}

	tagline, err := json.Marshal(request.Tagline)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tagline")
		return db.CreatePlatformParams{}, false
	}
	description, err := json.Marshal(request.Description)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid description")
		return db.CreatePlatformParams{}, false
	}

	return db.CreatePlatformParams{
		Slug:          request.Slug,
		Name:          request.Name,
		LogoUrl:       textValue(request.LogoURL),
		WebsiteUrl:    request.WebsiteURL,
		ReferralUrl:   textValue(request.ReferralURL),
		Tagline:       tagline,
		Description:   description,
		WorkTypes:     normalizeWorkTypes(request.WorkTypes),
		AvailableInID: boolValue(request.AvailableInID),
		Status:        request.Status,
		IsFeatured:    request.IsFeatured,
		SortOrder:     request.SortOrder,
	}, true
}

func validI18n(value map[string]string) bool {
	return value != nil &&
		strings.TrimSpace(value["id"]) != "" &&
		strings.TrimSpace(value["en"]) != ""
}

func normalizeWorkTypes(values []string) []string {
	if values == nil {
		return []string{}
	}
	result := make([]string, 0, len(values))
	seen := make(map[string]bool)
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return result
}

func textValue(value *string) pgtype.Text {
	if value == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *value, Valid: true}
}

func boolValue(value *bool) pgtype.Bool {
	if value == nil {
		return pgtype.Bool{}
	}
	return pgtype.Bool{Bool: *value, Valid: true}
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func toPlatformResponse(platform db.Platform) platformResponse {
	response := platformResponse{
		ID:         platform.ID.String(),
		Slug:       platform.Slug,
		Name:       platform.Name,
		WebsiteURL: platform.WebsiteUrl,
		WorkTypes:  platform.WorkTypes,
		Status:     platform.Status,
		IsFeatured: platform.IsFeatured,
		SortOrder:  platform.SortOrder,
	}
	if platform.LogoUrl.Valid {
		response.LogoURL = &platform.LogoUrl.String
	}
	if platform.ReferralUrl.Valid {
		response.ReferralURL = &platform.ReferralUrl.String
	}
	if platform.AvailableInID.Valid {
		value := platform.AvailableInID.Bool
		response.AvailableInID = &value
	}
	_ = json.Unmarshal(platform.Tagline, &response.Tagline)
	_ = json.Unmarshal(platform.Description, &response.Description)
	if platform.CreatedAt.Valid {
		response.CreatedAt = platform.CreatedAt.Time.UTC().Format("2006-01-02T15:04:05Z07:00")
	}
	if platform.UpdatedAt.Valid {
		response.UpdatedAt = platform.UpdatedAt.Time.UTC().Format("2006-01-02T15:04:05Z07:00")
	}
	return response
}
