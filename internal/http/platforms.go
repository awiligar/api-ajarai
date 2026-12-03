package http

import (
	"context"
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

type authenticatedUserIDKey struct{}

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

			ctx := context.WithValue(r.Context(), authenticatedUserIDKey{}, user.ID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func authenticatedUserID(ctx context.Context) (pgtype.UUID, bool) {
	userID, ok := ctx.Value(authenticatedUserIDKey{}).(pgtype.UUID)
	return userID, ok && userID.Valid
}

func (h *platformHandler) listPublic(w http.ResponseWriter, r *http.Request) {
	platforms, err := db.New(h.pool).ListActivePlatforms(r.Context())
	if err != nil {
		log.Printf("list platforms failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not list platforms")
		return
	}

	h.writeList(w, r, platforms)
}

func (h *platformHandler) listAdmin(w http.ResponseWriter, r *http.Request) {
	platforms, err := db.New(h.pool).ListPlatforms(r.Context())
	if err != nil {
		log.Printf("list admin platforms failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not list platforms")
		return
	}

	h.writeList(w, r, platforms)
}

func (h *platformHandler) writeList(w http.ResponseWriter, r *http.Request, platforms []db.Platform) {
	workTypesByPlatform := make(map[string][]string, len(platforms))
	if len(platforms) > 0 {
		platformIDs := make([]pgtype.UUID, 0, len(platforms))
		for _, platform := range platforms {
			platformIDs = append(platformIDs, platform.ID)
			workTypesByPlatform[platform.ID.String()] = []string{}
		}
		workTypes, err := db.New(h.pool).ListPlatformWorkTypesByPlatformIDs(r.Context(), platformIDs)
		if err != nil {
			log.Printf("list platform work types failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not list platforms")
			return
		}
		for _, workType := range workTypes {
			key := workType.PlatformID.String()
			workTypesByPlatform[key] = append(workTypesByPlatform[key], workType.WorkTypeCode)
		}
	}

	response := make([]platformResponse, 0, len(platforms))
	for _, platform := range platforms {
		response = append(response, toPlatformResponse(platform, workTypesByPlatform[platform.ID.String()]))
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *platformHandler) getPublic(w http.ResponseWriter, r *http.Request) {
	platform, err := db.New(h.pool).GetActivePlatformBySlug(r.Context(), chi.URLParam(r, "slug"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "platform not found")
		return
	}
	if err != nil {
		log.Printf("get platform failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not get platform")
		return
	}
	workTypes, err := db.New(h.pool).ListPlatformWorkTypesByPlatformID(r.Context(), platform.ID)
	if err != nil {
		log.Printf("list platform work types failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not get platform")
		return
	}
	writeJSON(w, http.StatusOK, toPlatformResponse(platform, workTypes))
}

func (h *platformHandler) getAdmin(w http.ResponseWriter, r *http.Request) {
	platform, err := db.New(h.pool).GetPlatformBySlug(r.Context(), chi.URLParam(r, "slug"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "platform not found")
		return
	}
	if err != nil {
		log.Printf("get admin platform failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not get platform")
		return
	}
	workTypes, err := db.New(h.pool).ListPlatformWorkTypesByPlatformID(r.Context(), platform.ID)
	if err != nil {
		log.Printf("list admin platform work types failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not get platform")
		return
	}
	writeJSON(w, http.StatusOK, toPlatformResponse(platform, workTypes))
}

func (h *platformHandler) create(w http.ResponseWriter, r *http.Request) {
	var request platformRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	params, workTypes, ok := validatePlatformRequest(w, request)
	if !ok {
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		log.Printf("begin platform creation failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not create platform")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	queries := db.New(tx)
	if !validateWorkTypeCodes(r.Context(), w, queries, workTypes, "work_types") {
		return
	}
	platform, err := queries.CreatePlatform(r.Context(), params)
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "platform slug already exists")
		return
	}
	if err != nil {
		log.Printf("create platform failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not create platform")
		return
	}
	if err := queries.CreatePlatformWorkTypes(r.Context(), db.CreatePlatformWorkTypesParams{
		PlatformID:    platform.ID,
		WorkTypeCodes: workTypes,
	}); err != nil {
		if isForeignKeyViolation(err) {
			writeError(w, http.StatusBadRequest, "work_types contains an unknown work type")
			return
		}
		log.Printf("create platform work types failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not create platform")
		return
	}
	responseWorkTypes, err := queries.ListPlatformWorkTypesByPlatformID(r.Context(), platform.ID)
	if err != nil {
		log.Printf("list created platform work types failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not create platform")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		log.Printf("commit platform creation failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not create platform")
		return
	}
	writeJSON(w, http.StatusCreated, toPlatformResponse(platform, responseWorkTypes))
}

func (h *platformHandler) update(w http.ResponseWriter, r *http.Request) {
	oldSlug := chi.URLParam(r, "slug")
	patch, ok := decodePatch(w, r, 4<<10,
		map[string]struct{}{
			"slug": {}, "name": {}, "logo_url": {}, "website_url": {}, "referral_url": {},
			"tagline": {}, "description": {}, "work_types": {}, "available_in_id": {},
			"status": {}, "is_featured": {}, "sort_order": {},
		},
		map[string]struct{}{"logo_url": {}, "referral_url": {}, "available_in_id": {}},
	)
	if !ok {
		return
	}
	if value, ok := patch["status"]; ok {
		var status string
		if err := json.Unmarshal(value, &status); err == nil && strings.TrimSpace(status) == "" {
			writeError(w, http.StatusBadRequest, "status is required")
			return
		}
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		log.Printf("begin platform update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update platform")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	queries := db.New(tx)
	current, err := queries.GetPlatformForUpdate(r.Context(), oldSlug)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "platform not found")
		return
	}
	if err != nil {
		log.Printf("get platform before update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update platform")
		return
	}

	currentWorkTypes, err := queries.ListPlatformWorkTypesByPlatformID(r.Context(), current.ID)
	if err != nil {
		log.Printf("get platform work types before update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update platform")
		return
	}
	request, err := platformToRequest(current, currentWorkTypes)
	if err != nil {
		log.Printf("decode platform before update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update platform")
		return
	}
	merged, err := mergePatch(request, patch)
	if err != nil {
		log.Printf("merge platform patch failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update platform")
		return
	}
	if err := json.Unmarshal(merged, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}

	params, workTypes, ok := validatePlatformRequest(w, request)
	if !ok {
		return
	}
	if _, updatesWorkTypes := patch["work_types"]; updatesWorkTypes &&
		!validateWorkTypeCodes(r.Context(), w, queries, workTypes, "work_types") {
		return
	}

	platform, err := queries.UpdatePlatform(r.Context(), db.UpdatePlatformParams{
		Slug:          oldSlug,
		Slug_2:        params.Slug,
		Name:          params.Name,
		LogoUrl:       params.LogoUrl,
		WebsiteUrl:    params.WebsiteUrl,
		ReferralUrl:   params.ReferralUrl,
		Tagline:       params.Tagline,
		Description:   params.Description,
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
	responseWorkTypes := currentWorkTypes
	if _, updatesWorkTypes := patch["work_types"]; updatesWorkTypes {
		if err := queries.DeletePlatformWorkTypesNotIn(r.Context(), db.DeletePlatformWorkTypesNotInParams{
			PlatformID:    platform.ID,
			WorkTypeCodes: workTypes,
		}); err != nil {
			if isForeignKeyViolation(err) {
				writeError(w, http.StatusConflict, "cannot remove a work type assigned to one of this platform's jobs")
				return
			}
			log.Printf("delete platform work types before update failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not update platform")
			return
		}
		if err := queries.CreatePlatformWorkTypes(r.Context(), db.CreatePlatformWorkTypesParams{
			PlatformID:    platform.ID,
			WorkTypeCodes: workTypes,
		}); err != nil {
			if isForeignKeyViolation(err) {
				writeError(w, http.StatusBadRequest, "work_types contains an unknown work type")
				return
			}
			log.Printf("create platform work types failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not update platform")
			return
		}
		responseWorkTypes, err = queries.ListPlatformWorkTypesByPlatformID(r.Context(), platform.ID)
		if err != nil {
			log.Printf("list updated platform work types failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not update platform")
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		log.Printf("commit platform update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update platform")
		return
	}
	writeJSON(w, http.StatusOK, toPlatformResponse(platform, responseWorkTypes))
}

func (h *platformHandler) delete(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	rows, err := db.New(h.pool).HidePlatform(r.Context(), slug)
	if err != nil {
		log.Printf("hide platform failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not delete platform")
		return
	}
	if rows == 0 {
		writeError(w, http.StatusNotFound, "platform not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func validatePlatformRequest(w http.ResponseWriter, request platformRequest) (db.CreatePlatformParams, []string, bool) {
	request.Slug = strings.ToLower(strings.TrimSpace(request.Slug))
	request.Name = strings.TrimSpace(request.Name)
	request.WebsiteURL = strings.TrimSpace(request.WebsiteURL)
	request.Status = strings.ToLower(strings.TrimSpace(request.Status))
	if request.Status == "" {
		request.Status = "draft"
	}

	if !slugPattern.MatchString(request.Slug) {
		writeError(w, http.StatusBadRequest, "invalid slug")
		return db.CreatePlatformParams{}, nil, false
	}
	if request.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return db.CreatePlatformParams{}, nil, false
	}
	if strings.TrimSpace(request.WebsiteURL) == "" {
		writeError(w, http.StatusBadRequest, "website_url is required")
		return db.CreatePlatformParams{}, nil, false
	}
	if !validI18n(request.Tagline) {
		writeError(w, http.StatusBadRequest, "tagline must contain id and en")
		return db.CreatePlatformParams{}, nil, false
	}
	if !validI18n(request.Description) {
		writeError(w, http.StatusBadRequest, "description must contain id and en")
		return db.CreatePlatformParams{}, nil, false
	}
	if request.Status != "draft" && request.Status != "active" && request.Status != "hidden" {
		writeError(w, http.StatusBadRequest, "status must be draft, active, or hidden")
		return db.CreatePlatformParams{}, nil, false
	}

	tagline, err := json.Marshal(request.Tagline)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tagline")
		return db.CreatePlatformParams{}, nil, false
	}
	description, err := json.Marshal(request.Description)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid description")
		return db.CreatePlatformParams{}, nil, false
	}

	return db.CreatePlatformParams{
		Slug:          request.Slug,
		Name:          request.Name,
		LogoUrl:       textValue(request.LogoURL),
		WebsiteUrl:    request.WebsiteURL,
		ReferralUrl:   textValue(request.ReferralURL),
		Tagline:       tagline,
		Description:   description,
		AvailableInID: boolValue(request.AvailableInID),
		Status:        request.Status,
		IsFeatured:    request.IsFeatured,
		SortOrder:     request.SortOrder,
	}, normalizeWorkTypes(request.WorkTypes), true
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
		value = strings.ToLower(strings.TrimSpace(value))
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

func toPlatformResponse(platform db.Platform, workTypes []string) platformResponse {
	response := platformResponse{
		ID:         platform.ID.String(),
		Slug:       platform.Slug,
		Name:       platform.Name,
		WebsiteURL: platform.WebsiteUrl,
		WorkTypes:  workTypes,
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

func platformToRequest(platform db.Platform, workTypes []string) (platformRequest, error) {
	request := platformRequest{
		Slug:       platform.Slug,
		Name:       platform.Name,
		WebsiteURL: platform.WebsiteUrl,
		WorkTypes:  append([]string{}, workTypes...),
		Status:     platform.Status,
		IsFeatured: platform.IsFeatured,
		SortOrder:  platform.SortOrder,
	}
	if platform.LogoUrl.Valid {
		request.LogoURL = &platform.LogoUrl.String
	}
	if platform.ReferralUrl.Valid {
		request.ReferralURL = &platform.ReferralUrl.String
	}
	if platform.AvailableInID.Valid {
		value := platform.AvailableInID.Bool
		request.AvailableInID = &value
	}
	if err := json.Unmarshal(platform.Tagline, &request.Tagline); err != nil {
		return platformRequest{}, err
	}
	if err := json.Unmarshal(platform.Description, &request.Description); err != nil {
		return platformRequest{}, err
	}
	return request, nil
}
