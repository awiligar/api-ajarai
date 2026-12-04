package http

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/awiligar/api-ajarai/internal/db"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type workTypeHandler struct {
	pool *pgxpool.Pool
}

type workTypeResponse struct {
	Code        string            `json:"code"`
	Name        map[string]string `json:"name"`
	Description map[string]string `json:"description"`
	SortOrder   int32             `json:"sort_order"`
	CreatedAt   string            `json:"created_at"`
	UpdatedAt   string            `json:"updated_at"`
}

type workTypeRequest struct {
	Code        string            `json:"code"`
	Name        map[string]string `json:"name"`
	Description map[string]string `json:"description"`
	SortOrder   int32             `json:"sort_order"`
}

var workTypeCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func newWorkTypeHandler(pool *pgxpool.Pool) *workTypeHandler {
	return &workTypeHandler{pool: pool}
}

func (h *workTypeHandler) create(w http.ResponseWriter, r *http.Request) {
	var request workTypeRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}

	request.Code = strings.ToLower(strings.TrimSpace(request.Code))
	if !workTypeCodePattern.MatchString(request.Code) {
		writeError(w, http.StatusBadRequest, "invalid code")
		return
	}
	if !validI18n(request.Name) {
		writeError(w, http.StatusBadRequest, "name must contain id and en")
		return
	}
	if !validI18n(request.Description) {
		writeError(w, http.StatusBadRequest, "description must contain id and en")
		return
	}

	name, err := json.Marshal(request.Name)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid name")
		return
	}
	description, err := json.Marshal(request.Description)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid description")
		return
	}

	workType, err := db.New(h.pool).CreateWorkType(r.Context(), db.CreateWorkTypeParams{
		Code:        request.Code,
		Name:        name,
		Description: description,
		SortOrder:   request.SortOrder,
	})
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "work type code already exists")
		return
	}
	if err != nil {
		log.Printf("create work type failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not create work type")
		return
	}

	response, err := toWorkTypeResponse(workType)
	if err != nil {
		log.Printf("decode created work type %q failed: %v", workType.Code, err)
		writeError(w, http.StatusInternalServerError, "could not create work type")
		return
	}
	writeJSON(w, http.StatusCreated, response)
}

func (h *workTypeHandler) list(w http.ResponseWriter, r *http.Request) {
	workTypes, err := db.New(h.pool).ListWorkTypes(r.Context())
	if err != nil {
		log.Printf("list work types failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not list work types")
		return
	}

	response := make([]workTypeResponse, 0, len(workTypes))
	for _, workType := range workTypes {
		item, err := toWorkTypeResponse(workType)
		if err != nil {
			log.Printf("decode work type %q failed: %v", workType.Code, err)
			writeError(w, http.StatusInternalServerError, "could not list work types")
			return
		}
		response = append(response, item)
	}
	writeJSON(w, http.StatusOK, response)
}

func validateWorkTypeCodes(
	ctx context.Context,
	w http.ResponseWriter,
	queries db.Querier,
	codes []string,
	field string,
) bool {
	if len(codes) == 0 {
		return true
	}
	found, err := queries.GetWorkTypesByCodes(ctx, codes)
	if err != nil {
		log.Printf("validate work type codes failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not validate work types")
		return false
	}
	if len(found) != len(codes) {
		writeError(w, http.StatusBadRequest, field+" contains an unknown work type")
		return false
	}
	return true
}

func validatePlatformSupportsWorkType(
	ctx context.Context,
	w http.ResponseWriter,
	queries db.Querier,
	platformID pgtype.UUID,
	code string,
) bool {
	supported, err := queries.PlatformSupportsWorkType(ctx, db.PlatformSupportsWorkTypeParams{
		PlatformID:   platformID,
		WorkTypeCode: code,
	})
	if err != nil {
		log.Printf("validate platform work type failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not validate platform work type")
		return false
	}
	if !supported {
		writeError(w, http.StatusBadRequest, "work_type is not supported by the selected platform")
		return false
	}
	return true
}

func toWorkTypeResponse(workType db.WorkType) (workTypeResponse, error) {
	response := workTypeResponse{
		Code:      workType.Code,
		SortOrder: workType.SortOrder,
	}
	if err := json.Unmarshal(workType.Name, &response.Name); err != nil {
		return workTypeResponse{}, err
	}
	if err := json.Unmarshal(workType.Description, &response.Description); err != nil {
		return workTypeResponse{}, err
	}
	if workType.CreatedAt.Valid {
		response.CreatedAt = workType.CreatedAt.Time.UTC().Format(time.RFC3339)
	}
	if workType.UpdatedAt.Valid {
		response.UpdatedAt = workType.UpdatedAt.Time.UTC().Format(time.RFC3339)
	}
	return response, nil
}
