package http

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/awiligar/api-ajarai/internal/db"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type planHandler struct {
	pool *pgxpool.Pool
}

type planRequest struct {
	Code         string            `json:"code"`
	Name         map[string]string `json:"name"`
	PriceIDR     int32             `json:"price_idr"`
	DurationDays *int32            `json:"duration_days"`
	IsActive     *bool             `json:"is_active"`
}

type planResponse struct {
	ID           string            `json:"id"`
	Code         string            `json:"code"`
	Name         map[string]string `json:"name"`
	PriceIDR     int32             `json:"price_idr"`
	DurationDays *int32            `json:"duration_days"`
	IsActive     bool              `json:"is_active"`
	CreatedAt    string            `json:"created_at"`
	UpdatedAt    string            `json:"updated_at"`
}

var planCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func newPlanHandler(pool *pgxpool.Pool) *planHandler {
	return &planHandler{pool: pool}
}

func (h *planHandler) list(w http.ResponseWriter, r *http.Request) {
	plans, err := db.New(h.pool).ListPlans(r.Context())
	if err != nil {
		log.Printf("list admin plans failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not list plans")
		return
	}
	response := make([]planResponse, 0, len(plans))
	for _, plan := range plans {
		item, err := toPlanResponse(plan)
		if err != nil {
			log.Printf("decode plan %q failed: %v", plan.Code, err)
			writeError(w, http.StatusInternalServerError, "could not list plans")
			return
		}
		response = append(response, item)
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *planHandler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := planIDFromRequest(w, r)
	if !ok {
		return
	}
	plan, err := db.New(h.pool).GetPlanByID(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "plan not found")
		return
	}
	if err != nil {
		log.Printf("get admin plan failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not get plan")
		return
	}
	response, err := toPlanResponse(plan)
	if err != nil {
		log.Printf("decode plan %q failed: %v", plan.Code, err)
		writeError(w, http.StatusInternalServerError, "could not get plan")
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *planHandler) create(w http.ResponseWriter, r *http.Request) {
	var request planRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	params, ok := validatePlanRequest(w, request)
	if !ok {
		return
	}
	name, err := json.Marshal(params.Name)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid name")
		return
	}
	plan, err := db.New(h.pool).CreatePlan(r.Context(), db.CreatePlanParams{
		Code:         params.Code,
		Name:         name,
		PriceIdr:     params.PriceIDR,
		DurationDays: nullablePlanDuration(params.DurationDays),
		IsActive:     *params.IsActive,
	})
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "plan code already exists")
		return
	}
	if err != nil {
		log.Printf("create plan failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not create plan")
		return
	}
	response, err := toPlanResponse(plan)
	if err != nil {
		log.Printf("decode created plan %q failed: %v", plan.Code, err)
		writeError(w, http.StatusInternalServerError, "could not create plan")
		return
	}
	writeJSON(w, http.StatusCreated, response)
}

func (h *planHandler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := planIDFromRequest(w, r)
	if !ok {
		return
	}
	patch, ok := decodePatch(w, r, 4<<10,
		map[string]struct{}{
			"name": {}, "price_idr": {}, "duration_days": {}, "is_active": {},
		},
		map[string]struct{}{"duration_days": {}},
	)
	if !ok {
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		log.Printf("begin plan update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update plan")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	queries := db.New(tx)
	current, err := queries.GetPlanForUpdate(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "plan not found")
		return
	}
	if err != nil {
		log.Printf("get plan before update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update plan")
		return
	}
	currentRequest, err := planToRequest(current)
	if err != nil {
		log.Printf("decode plan before update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update plan")
		return
	}
	merged, err := mergePatch(currentRequest, patch)
	if err != nil {
		log.Printf("merge plan patch failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update plan")
		return
	}
	var request planRequest
	if err := json.Unmarshal(merged, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	params, ok := validatePlanRequest(w, request)
	if !ok {
		return
	}
	name, err := json.Marshal(params.Name)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid name")
		return
	}

	plan, err := queries.UpdatePlan(r.Context(), db.UpdatePlanParams{
		ID:           id,
		Name:         name,
		PriceIdr:     params.PriceIDR,
		DurationDays: nullablePlanDuration(params.DurationDays),
		IsActive:     *params.IsActive,
	})
	if err != nil {
		log.Printf("update plan failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update plan")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		log.Printf("commit plan update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not update plan")
		return
	}
	response, err := toPlanResponse(plan)
	if err != nil {
		log.Printf("decode updated plan %q failed: %v", plan.Code, err)
		writeError(w, http.StatusInternalServerError, "could not update plan")
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *planHandler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := planIDFromRequest(w, r)
	if !ok {
		return
	}
	rows, err := db.New(h.pool).DeactivatePlan(r.Context(), id)
	if err != nil {
		log.Printf("deactivate plan failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not deactivate plan")
		return
	}
	if rows == 0 {
		writeError(w, http.StatusNotFound, "plan not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func validatePlanRequest(w http.ResponseWriter, request planRequest) (planRequest, bool) {
	request.Code = strings.ToLower(strings.TrimSpace(request.Code))
	if !planCodePattern.MatchString(request.Code) {
		writeError(w, http.StatusBadRequest, "invalid code")
		return planRequest{}, false
	}
	if !validI18n(request.Name) {
		writeError(w, http.StatusBadRequest, "name must contain id and en")
		return planRequest{}, false
	}
	if request.PriceIDR <= 0 {
		writeError(w, http.StatusBadRequest, "price_idr must be greater than zero")
		return planRequest{}, false
	}
	if request.DurationDays != nil && *request.DurationDays <= 0 {
		writeError(w, http.StatusBadRequest, "duration_days must be greater than zero or null")
		return planRequest{}, false
	}
	if request.IsActive == nil {
		active := true
		request.IsActive = &active
	}
	return request, true
}

func planIDFromRequest(w http.ResponseWriter, r *http.Request) (pgtype.UUID, bool) {
	var id pgtype.UUID
	if err := id.Scan(chi.URLParam(r, "planID")); err != nil {
		writeError(w, http.StatusBadRequest, "invalid plan id")
		return pgtype.UUID{}, false
	}
	return id, true
}

func nullablePlanDuration(days *int32) pgtype.Int4 {
	if days == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: *days, Valid: true}
}

func planToRequest(plan db.Plan) (planRequest, error) {
	request := planRequest{
		Code:     plan.Code,
		PriceIDR: plan.PriceIdr,
		IsActive: &plan.IsActive,
	}
	if plan.DurationDays.Valid {
		days := plan.DurationDays.Int32
		request.DurationDays = &days
	}
	if err := json.Unmarshal(plan.Name, &request.Name); err != nil {
		return planRequest{}, err
	}
	return request, nil
}

func toPlanResponse(plan db.Plan) (planResponse, error) {
	response := planResponse{
		ID:        plan.ID.String(),
		Code:      plan.Code,
		PriceIDR:  plan.PriceIdr,
		IsActive:  plan.IsActive,
		CreatedAt: plan.CreatedAt.Time.UTC().Format(time.RFC3339),
		UpdatedAt: plan.UpdatedAt.Time.UTC().Format(time.RFC3339),
	}
	if plan.DurationDays.Valid {
		days := plan.DurationDays.Int32
		response.DurationDays = &days
	}
	if err := json.Unmarshal(plan.Name, &response.Name); err != nil {
		return planResponse{}, err
	}
	return response, nil
}
