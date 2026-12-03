package http

import (
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/awiligar/api-ajarai/internal/db"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type jobHandler struct {
	pool *pgxpool.Pool
}

type jobRequest struct {
	PlatformID  string            `json:"platform_id"`
	Slug        string            `json:"slug"`
	Title       map[string]string `json:"title"`
	Description map[string]string `json:"description"`
	WorkType    string            `json:"work_type"`
	PayMin      *float64          `json:"pay_min"`
	PayMax      *float64          `json:"pay_max"`
	PayCurrency *string           `json:"pay_currency"`
	PayUnit     *string           `json:"pay_unit"`
	ApplyURL    *string           `json:"apply_url"`
	Status      string            `json:"status"`
	ExpiresAt   *time.Time        `json:"expires_at"`
}

type jobResponse struct {
	ID          string            `json:"id"`
	PlatformID  string            `json:"platform_id"`
	Slug        string            `json:"slug"`
	Title       map[string]string `json:"title"`
	Description map[string]string `json:"description"`
	WorkType    string            `json:"work_type"`
	PayMin      *float64          `json:"pay_min"`
	PayMax      *float64          `json:"pay_max"`
	PayCurrency *string           `json:"pay_currency"`
	PayUnit     *string           `json:"pay_unit"`
	ApplyURL    *string           `json:"apply_url"`
	Status      string            `json:"status"`
	ExpiresAt   *string           `json:"expires_at"`
	CreatedAt   string            `json:"created_at"`
	UpdatedAt   string            `json:"updated_at"`
}

func newJobHandler(pool *pgxpool.Pool) *jobHandler {
	return &jobHandler{pool: pool}
}

func (h *jobHandler) listPublic(w http.ResponseWriter, r *http.Request) {
	jobs, err := db.New(h.pool).ListPublicJobs(r.Context())
	if err != nil {
		log.Printf("list active jobs failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not list jobs")
		return
	}
	h.writeList(w, jobs)
}

func (h *jobHandler) listAdmin(w http.ResponseWriter, r *http.Request) {
	jobs, err := db.New(h.pool).ListJobs(r.Context())
	if err != nil {
		log.Printf("list jobs failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not list jobs")
		return
	}
	h.writeList(w, jobs)
}

func (h *jobHandler) writeList(w http.ResponseWriter, jobs []db.Job) {
	response := make([]jobResponse, 0, len(jobs))
	for _, job := range jobs {
		response = append(response, toJobResponse(job))
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *jobHandler) getPublic(w http.ResponseWriter, r *http.Request) {
	job, err := db.New(h.pool).GetPublicJobBySlug(r.Context(), chi.URLParam(r, "slug"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}
	if err != nil {
		log.Printf("get active job failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not get job")
		return
	}
	writeJSON(w, http.StatusOK, toJobResponse(job))
}

func (h *jobHandler) getAdmin(w http.ResponseWriter, r *http.Request) {
	job, err := db.New(h.pool).GetJobBySlug(r.Context(), chi.URLParam(r, "slug"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}
	if err != nil {
		log.Printf("get job failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not get job")
		return
	}
	writeJSON(w, http.StatusOK, toJobResponse(job))
}

func (h *jobHandler) create(w http.ResponseWriter, r *http.Request) {
	var request jobRequest
	if err := decodeJSONLimit(w, r, &request, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	params, ok := validateJobRequest(w, request)
	if !ok {
		return
	}
	if !validateWorkTypeCodes(r.Context(), w, db.New(h.pool), []string{params.WorkType}, "work_type") {
		return
	}
	if !validatePlatformSupportsWorkType(r.Context(), w, db.New(h.pool), params.PlatformID, params.WorkType) {
		return
	}

	job, err := db.New(h.pool).CreateJob(r.Context(), params)
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "job slug already exists")
		return
	}
	if isForeignKeyViolation(err) {
		writeError(w, http.StatusBadRequest, "platform_id or work_type is invalid")
		return
	}
	if err != nil {
		log.Printf("create job failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not create job")
		return
	}
	writeJSON(w, http.StatusCreated, toJobResponse(job))
}

func (h *jobHandler) update(w http.ResponseWriter, r *http.Request) {
	oldSlug := chi.URLParam(r, "slug")
	patch, ok := decodePatch(w, r, 1<<20,
		map[string]struct{}{
			"platform_id": {}, "slug": {}, "title": {}, "description": {}, "work_type": {},
			"pay_min": {}, "pay_max": {}, "pay_currency": {}, "pay_unit": {},
			"apply_url": {}, "status": {}, "expires_at": {},
		},
		map[string]struct{}{
			"pay_min": {}, "pay_max": {}, "pay_currency": {}, "pay_unit": {},
			"apply_url": {}, "expires_at": {},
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
		log.Printf("begin job update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update job")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	queries := db.New(tx)
	current, err := queries.GetJobForUpdate(r.Context(), oldSlug)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}
	if err != nil {
		log.Printf("get job before update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update job")
		return
	}

	request, err := jobToRequest(current)
	if err != nil {
		log.Printf("decode job before update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update job")
		return
	}
	merged, err := mergePatch(request, patch)
	if err != nil {
		log.Printf("merge job patch failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update job")
		return
	}
	if err := json.Unmarshal(merged, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}

	params, ok := validateJobRequest(w, request)
	if !ok {
		return
	}
	if _, updatesWorkType := patch["work_type"]; updatesWorkType &&
		!validateWorkTypeCodes(r.Context(), w, queries, []string{params.WorkType}, "work_type") {
		return
	}
	_, updatesPlatformID := patch["platform_id"]
	_, updatesWorkType := patch["work_type"]
	if (updatesPlatformID || updatesWorkType) &&
		!validatePlatformSupportsWorkType(r.Context(), w, queries, params.PlatformID, params.WorkType) {
		return
	}

	job, err := queries.UpdateJob(r.Context(), db.UpdateJobParams{
		Slug:        oldSlug,
		PlatformID:  params.PlatformID,
		Slug_2:      params.Slug,
		Title:       params.Title,
		Description: params.Description,
		WorkType:    params.WorkType,
		PayMin:      params.PayMin,
		PayMax:      params.PayMax,
		PayCurrency: params.PayCurrency,
		PayUnit:     params.PayUnit,
		ApplyUrl:    params.ApplyUrl,
		Status:      params.Status,
		ExpiresAt:   params.ExpiresAt,
	})
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "job slug already exists")
		return
	}
	if isForeignKeyViolation(err) {
		writeError(w, http.StatusBadRequest, "platform_id or work_type is invalid")
		return
	}
	if err != nil {
		log.Printf("update job failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update job")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		log.Printf("commit job update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update job")
		return
	}
	writeJSON(w, http.StatusOK, toJobResponse(job))
}

func (h *jobHandler) delete(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if _, err := db.New(h.pool).GetJobBySlug(r.Context(), slug); errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "job not found")
		return
	} else if err != nil {
		log.Printf("get job before delete failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not delete job")
		return
	}

	if err := db.New(h.pool).DeleteJob(r.Context(), slug); err != nil {
		log.Printf("delete job failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not delete job")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func validateJobRequest(w http.ResponseWriter, request jobRequest) (db.CreateJobParams, bool) {
	request.Slug = strings.ToLower(strings.TrimSpace(request.Slug))
	request.WorkType = strings.ToLower(strings.TrimSpace(request.WorkType))
	request.Status = strings.ToLower(strings.TrimSpace(request.Status))
	if request.Status == "" {
		request.Status = "draft"
	}
	if request.PayUnit != nil {
		value := strings.ToLower(strings.TrimSpace(*request.PayUnit))
		request.PayUnit = &value
	}
	if request.PayCurrency != nil {
		value := strings.ToUpper(strings.TrimSpace(*request.PayCurrency))
		request.PayCurrency = &value
	}
	if request.ApplyURL != nil {
		value := strings.TrimSpace(*request.ApplyURL)
		request.ApplyURL = &value
	}

	if !slugPattern.MatchString(request.Slug) {
		writeError(w, http.StatusBadRequest, "invalid slug")
		return db.CreateJobParams{}, false
	}
	if strings.TrimSpace(request.PlatformID) == "" {
		writeError(w, http.StatusBadRequest, "platform_id is required")
		return db.CreateJobParams{}, false
	}
	var platformID pgtype.UUID
	if err := platformID.Scan(strings.TrimSpace(request.PlatformID)); err != nil {
		writeError(w, http.StatusBadRequest, "invalid platform_id")
		return db.CreateJobParams{}, false
	}
	if !validI18n(request.Title) {
		writeError(w, http.StatusBadRequest, "title must contain id and en")
		return db.CreateJobParams{}, false
	}
	if !validI18n(request.Description) {
		writeError(w, http.StatusBadRequest, "description must contain id and en")
		return db.CreateJobParams{}, false
	}
	if request.WorkType == "" {
		writeError(w, http.StatusBadRequest, "work_type is required")
		return db.CreateJobParams{}, false
	}
	if request.Status != "draft" && request.Status != "active" && request.Status != "closed" {
		writeError(w, http.StatusBadRequest, "status must be draft, active, or closed")
		return db.CreateJobParams{}, false
	}
	if request.PayUnit != nil && *request.PayUnit != "" &&
		*request.PayUnit != "hour" && *request.PayUnit != "task" &&
		*request.PayUnit != "month" && *request.PayUnit != "project" {
		writeError(w, http.StatusBadRequest, "pay_unit must be hour, task, month, or project")
		return db.CreateJobParams{}, false
	}
	if request.PayMin != nil && request.PayMax != nil && *request.PayMax < *request.PayMin {
		writeError(w, http.StatusBadRequest, "pay_max must be greater than or equal to pay_min")
		return db.CreateJobParams{}, false
	}

	title, err := json.Marshal(request.Title)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid title")
		return db.CreateJobParams{}, false
	}
	description, err := json.Marshal(request.Description)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid description")
		return db.CreateJobParams{}, false
	}
	payMin, ok := numericValue(request.PayMin)
	if !ok {
		writeError(w, http.StatusBadRequest, "pay_min must be a non-negative amount with at most two decimal places")
		return db.CreateJobParams{}, false
	}
	payMax, ok := numericValue(request.PayMax)
	if !ok {
		writeError(w, http.StatusBadRequest, "pay_max must be a non-negative amount with at most two decimal places")
		return db.CreateJobParams{}, false
	}
	payUnit := textValue(request.PayUnit)
	if request.PayUnit != nil && *request.PayUnit == "" {
		payUnit = pgtype.Text{}
	}

	expiresAt := pgtype.Timestamptz{}
	if request.ExpiresAt != nil {
		expiresAt = pgtype.Timestamptz{Time: *request.ExpiresAt, Valid: true}
	}

	return db.CreateJobParams{
		PlatformID:  platformID,
		Slug:        request.Slug,
		Title:       title,
		Description: description,
		WorkType:    request.WorkType,
		PayMin:      payMin,
		PayMax:      payMax,
		PayCurrency: textValue(request.PayCurrency),
		PayUnit:     payUnit,
		ApplyUrl:    textValue(request.ApplyURL),
		Status:      request.Status,
		ExpiresAt:   expiresAt,
	}, true
}

func numericValue(value *float64) (pgtype.Numeric, bool) {
	if value == nil {
		return pgtype.Numeric{}, true
	}
	if math.IsNaN(*value) || math.IsInf(*value, 0) || *value < 0 || *value > 9999999999.99 {
		return pgtype.Numeric{}, false
	}
	formatted := strconv.FormatFloat(*value, 'f', -1, 64)
	if dot := strings.IndexByte(formatted, '.'); dot >= 0 && len(formatted)-dot-1 > 2 {
		return pgtype.Numeric{}, false
	}
	var result pgtype.Numeric
	if err := result.Scan(strconv.FormatFloat(*value, 'f', 2, 64)); err != nil {
		return pgtype.Numeric{}, false
	}
	return result, true
}

func isForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

func toJobResponse(job db.Job) jobResponse {
	response := jobResponse{
		ID:         job.ID.String(),
		PlatformID: job.PlatformID.String(),
		Slug:       job.Slug,
		WorkType:   job.WorkType,
		Status:     job.Status,
	}
	_ = json.Unmarshal(job.Title, &response.Title)
	_ = json.Unmarshal(job.Description, &response.Description)
	if job.PayMin.Valid {
		value, err := job.PayMin.Float64Value()
		if err == nil && value.Valid {
			response.PayMin = &value.Float64
		}
	}
	if job.PayMax.Valid {
		value, err := job.PayMax.Float64Value()
		if err == nil && value.Valid {
			response.PayMax = &value.Float64
		}
	}
	if job.PayCurrency.Valid {
		response.PayCurrency = &job.PayCurrency.String
	}
	if job.PayUnit.Valid {
		response.PayUnit = &job.PayUnit.String
	}
	if job.ApplyUrl.Valid {
		response.ApplyURL = &job.ApplyUrl.String
	}
	if job.ExpiresAt.Valid {
		value := job.ExpiresAt.Time.UTC().Format(time.RFC3339)
		response.ExpiresAt = &value
	}
	if job.CreatedAt.Valid {
		response.CreatedAt = job.CreatedAt.Time.UTC().Format(time.RFC3339)
	}
	if job.UpdatedAt.Valid {
		response.UpdatedAt = job.UpdatedAt.Time.UTC().Format(time.RFC3339)
	}
	return response
}

func jobToRequest(job db.Job) (jobRequest, error) {
	request := jobRequest{
		PlatformID: job.PlatformID.String(),
		Slug:       job.Slug,
		WorkType:   job.WorkType,
		Status:     job.Status,
	}
	if err := json.Unmarshal(job.Title, &request.Title); err != nil {
		return jobRequest{}, err
	}
	if err := json.Unmarshal(job.Description, &request.Description); err != nil {
		return jobRequest{}, err
	}
	if job.PayMin.Valid {
		value, err := job.PayMin.Float64Value()
		if err != nil {
			return jobRequest{}, err
		}
		request.PayMin = &value.Float64
	}
	if job.PayMax.Valid {
		value, err := job.PayMax.Float64Value()
		if err != nil {
			return jobRequest{}, err
		}
		request.PayMax = &value.Float64
	}
	if job.PayCurrency.Valid {
		request.PayCurrency = &job.PayCurrency.String
	}
	if job.PayUnit.Valid {
		request.PayUnit = &job.PayUnit.String
	}
	if job.ApplyUrl.Valid {
		request.ApplyURL = &job.ApplyUrl.String
	}
	if job.ExpiresAt.Valid {
		value := job.ExpiresAt.Time
		request.ExpiresAt = &value
	}
	return request, nil
}
