package http

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"regexp"
	"strings"
	"time"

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
	AlternateName *string           `json:"alternate_name"`
	ParentCompany *string           `json:"parent_company"`
	BusinessModel *string           `json:"business_model"`
	LogoURL       *string           `json:"logo_url"`
	WebsiteURL    string            `json:"website_url"`
	ReferralURL   *string           `json:"referral_url"`
	Tagline       map[string]string `json:"tagline"`
	Overview      map[string]string `json:"overview"`
	Rating        *platformRating   `json:"rating"`
	TypicalPay    *platformPay      `json:"typical_pay"`
	WorkTypes     []string          `json:"work_types"`
	Status        string            `json:"status"`
	IsFeatured    bool              `json:"is_featured"`
	SortOrder     int32             `json:"sort_order"`
}

type platformResponse struct {
	ID            string            `json:"id"`
	Slug          string            `json:"slug"`
	Name          string            `json:"name"`
	AlternateName *string           `json:"alternate_name"`
	ParentCompany *string           `json:"parent_company"`
	BusinessModel *string           `json:"business_model"`
	LogoURL       *string           `json:"logo_url"`
	WebsiteURL    string            `json:"website_url"`
	ReferralURL   *string           `json:"referral_url"`
	Tagline       map[string]string `json:"tagline"`
	Overview      map[string]string `json:"overview"`
	Rating        *platformRating   `json:"rating"`
	TypicalPay    *platformPay      `json:"typical_pay"`
	WorkTypes     []string          `json:"work_types"`
	Status        string            `json:"status"`
	IsFeatured    bool              `json:"is_featured"`
	SortOrder     int32             `json:"sort_order"`
	CreatedAt     string            `json:"created_at"`
	UpdatedAt     string            `json:"updated_at"`
}

type platformRating struct {
	Source      string  `json:"source"`
	Score       float64 `json:"score"`
	ReviewCount *int32  `json:"review_count,omitempty"`
	URL         *string `json:"url,omitempty"`
	AsOf        *string `json:"as_of,omitempty"`
}

type platformPay struct {
	Amount     float64 `json:"amount"`
	Currency   string  `json:"currency"`
	Unit       string  `json:"unit"`
	SampleSize *int32  `json:"sample_size,omitempty"`
	AsOf       *string `json:"as_of,omitempty"`
}

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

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
		item, err := toPlatformResponse(platform, workTypesByPlatform[platform.ID.String()])
		if err != nil {
			log.Printf("decode platform response failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not list platforms")
			return
		}
		response = append(response, item)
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
	response, err := toPlatformResponse(platform, workTypes)
	if err != nil {
		log.Printf("decode platform response failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not get platform")
		return
	}
	writeJSON(w, http.StatusOK, response)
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
	response, err := toPlatformResponse(platform, workTypes)
	if err != nil {
		log.Printf("decode admin platform response failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not get platform")
		return
	}
	writeJSON(w, http.StatusOK, response)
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
	response, err := toPlatformResponse(platform, responseWorkTypes)
	if err != nil {
		log.Printf("decode created platform response failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not create platform")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		log.Printf("commit platform creation failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not create platform")
		return
	}
	writeJSON(w, http.StatusCreated, response)
}

func (h *platformHandler) update(w http.ResponseWriter, r *http.Request) {
	oldSlug := chi.URLParam(r, "slug")
	patch, ok := decodePatch(w, r, 4<<10,
		map[string]struct{}{
			"slug": {}, "name": {}, "alternate_name": {}, "parent_company": {}, "business_model": {},
			"logo_url": {}, "website_url": {}, "referral_url": {}, "tagline": {}, "overview": {},
			"rating": {}, "typical_pay": {}, "work_types": {},
			"status": {}, "is_featured": {}, "sort_order": {},
		},
		map[string]struct{}{
			"alternate_name": {}, "parent_company": {}, "business_model": {}, "logo_url": {},
			"referral_url": {}, "rating": {}, "typical_pay": {},
		},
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
		Slug:                 oldSlug,
		Slug_2:               params.Slug,
		Name:                 params.Name,
		AlternateName:        params.AlternateName,
		ParentCompany:        params.ParentCompany,
		BusinessModel:        params.BusinessModel,
		LogoUrl:              params.LogoUrl,
		WebsiteUrl:           params.WebsiteUrl,
		ReferralUrl:          params.ReferralUrl,
		Tagline:              params.Tagline,
		Overview:             params.Overview,
		RatingSource:         params.RatingSource,
		RatingScore:          params.RatingScore,
		RatingReviewCount:    params.RatingReviewCount,
		RatingUrl:            params.RatingUrl,
		RatingAsOf:           params.RatingAsOf,
		TypicalPayAmount:     params.TypicalPayAmount,
		TypicalPayCurrency:   params.TypicalPayCurrency,
		TypicalPayUnit:       params.TypicalPayUnit,
		TypicalPaySampleSize: params.TypicalPaySampleSize,
		TypicalPayAsOf:       params.TypicalPayAsOf,
		Status:               params.Status,
		IsFeatured:           params.IsFeatured,
		SortOrder:            params.SortOrder,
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
	response, err := toPlatformResponse(platform, responseWorkTypes)
	if err != nil {
		log.Printf("decode updated platform response failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update platform")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		log.Printf("commit platform update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update platform")
		return
	}
	writeJSON(w, http.StatusOK, response)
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
	request.AlternateName = cleanOptionalText(request.AlternateName)
	request.ParentCompany = cleanOptionalText(request.ParentCompany)
	request.BusinessModel = cleanOptionalText(request.BusinessModel)
	request.LogoURL = cleanOptionalText(request.LogoURL)
	request.ReferralURL = cleanOptionalText(request.ReferralURL)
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
	if !validI18n(request.Overview) {
		writeError(w, http.StatusBadRequest, "overview must contain id and en")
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
	overview, err := json.Marshal(request.Overview)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid overview")
		return db.CreatePlatformParams{}, nil, false
	}

	ratingSource := pgtype.Text{}
	ratingScore := pgtype.Numeric{}
	ratingReviewCount := pgtype.Int4{}
	ratingURL := pgtype.Text{}
	ratingAsOf := pgtype.Date{}
	if request.Rating != nil {
		request.Rating.Source = strings.TrimSpace(request.Rating.Source)
		request.Rating.URL = cleanOptionalText(request.Rating.URL)
		if request.Rating.Source == "" || math.IsNaN(request.Rating.Score) ||
			math.IsInf(request.Rating.Score, 0) || request.Rating.Score < 0 ||
			request.Rating.Score > 5 {
			writeError(w, http.StatusBadRequest, "rating requires a source and a score from 0 to 5")
			return db.CreatePlatformParams{}, nil, false
		}
		var ok bool
		ratingScore, ok = numericValue(&request.Rating.Score)
		if !ok {
			writeError(w, http.StatusBadRequest, "rating.score must have at most two decimal places")
			return db.CreatePlatformParams{}, nil, false
		}
		ratingSource = textValue(&request.Rating.Source)
		ratingURL = textValue(request.Rating.URL)
		if request.Rating.ReviewCount != nil {
			if *request.Rating.ReviewCount < 0 {
				writeError(w, http.StatusBadRequest, "rating.review_count must not be negative")
				return db.CreatePlatformParams{}, nil, false
			}
			ratingReviewCount = pgtype.Int4{Int32: *request.Rating.ReviewCount, Valid: true}
		}
		var validDate bool
		ratingAsOf, validDate = dateValue(request.Rating.AsOf)
		if !validDate {
			writeError(w, http.StatusBadRequest, "rating.as_of must be a date in YYYY-MM-DD format")
			return db.CreatePlatformParams{}, nil, false
		}
	}

	typicalPayAmount := pgtype.Numeric{}
	typicalPayCurrency := pgtype.Text{}
	typicalPayUnit := pgtype.Text{}
	typicalPaySampleSize := pgtype.Int4{}
	typicalPayAsOf := pgtype.Date{}
	if request.TypicalPay != nil {
		request.TypicalPay.Currency = strings.ToUpper(strings.TrimSpace(request.TypicalPay.Currency))
		request.TypicalPay.Unit = strings.ToLower(strings.TrimSpace(request.TypicalPay.Unit))
		if math.IsNaN(request.TypicalPay.Amount) || math.IsInf(request.TypicalPay.Amount, 0) ||
			request.TypicalPay.Amount <= 0 {
			writeError(w, http.StatusBadRequest, "typical_pay.amount must be greater than zero")
			return db.CreatePlatformParams{}, nil, false
		}
		if !currencyPattern.MatchString(request.TypicalPay.Currency) {
			writeError(w, http.StatusBadRequest, "typical_pay.currency must be a three-letter currency code")
			return db.CreatePlatformParams{}, nil, false
		}
		if request.TypicalPay.Unit != "hour" && request.TypicalPay.Unit != "task" &&
			request.TypicalPay.Unit != "month" && request.TypicalPay.Unit != "project" {
			writeError(w, http.StatusBadRequest, "typical_pay.unit must be hour, task, month, or project")
			return db.CreatePlatformParams{}, nil, false
		}
		var ok bool
		typicalPayAmount, ok = numericValue(&request.TypicalPay.Amount)
		if !ok {
			writeError(w, http.StatusBadRequest, "typical_pay.amount must have at most two decimal places")
			return db.CreatePlatformParams{}, nil, false
		}
		typicalPayCurrency = textValue(&request.TypicalPay.Currency)
		typicalPayUnit = textValue(&request.TypicalPay.Unit)
		if request.TypicalPay.SampleSize != nil {
			if *request.TypicalPay.SampleSize <= 0 {
				writeError(w, http.StatusBadRequest, "typical_pay.sample_size must be greater than zero")
				return db.CreatePlatformParams{}, nil, false
			}
			typicalPaySampleSize = pgtype.Int4{Int32: *request.TypicalPay.SampleSize, Valid: true}
		}
		var validDate bool
		typicalPayAsOf, validDate = dateValue(request.TypicalPay.AsOf)
		if !validDate {
			writeError(w, http.StatusBadRequest, "typical_pay.as_of must be a date in YYYY-MM-DD format")
			return db.CreatePlatformParams{}, nil, false
		}
	}

	return db.CreatePlatformParams{
		Slug:                 request.Slug,
		Name:                 request.Name,
		AlternateName:        textValue(request.AlternateName),
		ParentCompany:        textValue(request.ParentCompany),
		BusinessModel:        textValue(request.BusinessModel),
		LogoUrl:              textValue(request.LogoURL),
		WebsiteUrl:           request.WebsiteURL,
		ReferralUrl:          textValue(request.ReferralURL),
		Tagline:              tagline,
		Overview:             overview,
		RatingSource:         ratingSource,
		RatingScore:          ratingScore,
		RatingReviewCount:    ratingReviewCount,
		RatingUrl:            ratingURL,
		RatingAsOf:           ratingAsOf,
		TypicalPayAmount:     typicalPayAmount,
		TypicalPayCurrency:   typicalPayCurrency,
		TypicalPayUnit:       typicalPayUnit,
		TypicalPaySampleSize: typicalPaySampleSize,
		TypicalPayAsOf:       typicalPayAsOf,
		Status:               request.Status,
		IsFeatured:           request.IsFeatured,
		SortOrder:            request.SortOrder,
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

func cleanOptionalText(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func dateValue(value *string) (pgtype.Date, bool) {
	if value == nil {
		return pgtype.Date{}, true
	}
	parsed, err := time.Parse("2006-01-02", *value)
	if err != nil || parsed.Format("2006-01-02") != *value {
		return pgtype.Date{}, false
	}
	return pgtype.Date{Time: parsed, Valid: true}, true
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func toPlatformResponse(platform db.Platform, workTypes []string) (platformResponse, error) {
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
	if platform.AlternateName.Valid {
		response.AlternateName = &platform.AlternateName.String
	}
	if platform.ParentCompany.Valid {
		response.ParentCompany = &platform.ParentCompany.String
	}
	if platform.BusinessModel.Valid {
		response.BusinessModel = &platform.BusinessModel.String
	}
	if platform.LogoUrl.Valid {
		response.LogoURL = &platform.LogoUrl.String
	}
	if platform.ReferralUrl.Valid {
		response.ReferralURL = &platform.ReferralUrl.String
	}
	if err := json.Unmarshal(platform.Tagline, &response.Tagline); err != nil {
		return platformResponse{}, err
	}
	if err := json.Unmarshal(platform.Overview, &response.Overview); err != nil {
		return platformResponse{}, err
	}
	if platform.RatingSource.Valid != platform.RatingScore.Valid {
		return platformResponse{}, errors.New("platform rating source and score must both be set")
	}
	if platform.RatingSource.Valid {
		score, err := numericFloat64(platform.RatingScore)
		if err != nil {
			return platformResponse{}, err
		}
		response.Rating = &platformRating{
			Source:      platform.RatingSource.String,
			Score:       score,
			ReviewCount: int4Pointer(platform.RatingReviewCount),
			URL:         textPointer(platform.RatingUrl),
			AsOf:        datePointer(platform.RatingAsOf),
		}
	}
	hasTypicalPay := platform.TypicalPayAmount.Valid && platform.TypicalPayCurrency.Valid &&
		platform.TypicalPayUnit.Valid
	if (platform.TypicalPayAmount.Valid || platform.TypicalPayCurrency.Valid ||
		platform.TypicalPayUnit.Valid) && !hasTypicalPay {
		return platformResponse{}, errors.New("platform typical pay amount, currency, and unit must all be set")
	}
	if hasTypicalPay {
		amount, err := numericFloat64(platform.TypicalPayAmount)
		if err != nil {
			return platformResponse{}, err
		}
		response.TypicalPay = &platformPay{
			Amount:     amount,
			Currency:   platform.TypicalPayCurrency.String,
			Unit:       platform.TypicalPayUnit.String,
			SampleSize: int4Pointer(platform.TypicalPaySampleSize),
			AsOf:       datePointer(platform.TypicalPayAsOf),
		}
	}
	if platform.CreatedAt.Valid {
		response.CreatedAt = platform.CreatedAt.Time.UTC().Format("2006-01-02T15:04:05Z07:00")
	}
	if platform.UpdatedAt.Valid {
		response.UpdatedAt = platform.UpdatedAt.Time.UTC().Format("2006-01-02T15:04:05Z07:00")
	}
	return response, nil
}

func platformToRequest(platform db.Platform, workTypes []string) (platformRequest, error) {
	response, err := toPlatformResponse(platform, workTypes)
	if err != nil {
		return platformRequest{}, err
	}
	return platformRequest{
		Slug:          response.Slug,
		Name:          response.Name,
		AlternateName: response.AlternateName,
		ParentCompany: response.ParentCompany,
		BusinessModel: response.BusinessModel,
		LogoURL:       response.LogoURL,
		WebsiteURL:    response.WebsiteURL,
		ReferralURL:   response.ReferralURL,
		Tagline:       response.Tagline,
		Overview:      response.Overview,
		Rating:        response.Rating,
		TypicalPay:    response.TypicalPay,
		WorkTypes:     append([]string{}, workTypes...),
		Status:        response.Status,
		IsFeatured:    response.IsFeatured,
		SortOrder:     response.SortOrder,
	}, nil
}

func numericFloat64(value pgtype.Numeric) (float64, error) {
	floatValue, err := value.Float64Value()
	if err != nil {
		return 0, err
	}
	if !floatValue.Valid {
		return 0, errors.New("expected a non-null numeric value")
	}
	return floatValue.Float64, nil
}

func int4Pointer(value pgtype.Int4) *int32 {
	if !value.Valid {
		return nil
	}
	return &value.Int32
}

func textPointer(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

func datePointer(value pgtype.Date) *string {
	if !value.Valid {
		return nil
	}
	formatted := value.Time.Format("2006-01-02")
	return &formatted
}
