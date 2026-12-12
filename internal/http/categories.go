package http

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/awiligar/api-ajarai/internal/db"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	uncategorizedCategoryID   = "00000000-0000-4000-8000-000000000001"
	uncategorizedCategorySlug = "uncategorized"
)

type categoryHandler struct {
	pool *pgxpool.Pool
}

type categoryRequest struct {
	Slug        string            `json:"slug"`
	Name        map[string]string `json:"name"`
	Description map[string]string `json:"description"`
	SortOrder   int32             `json:"sort_order"`
}

type categoryResponse struct {
	ID          string            `json:"id"`
	Slug        string            `json:"slug"`
	Name        map[string]string `json:"name"`
	Description map[string]string `json:"description,omitempty"`
	SortOrder   int32             `json:"sort_order"`
	CreatedAt   string            `json:"created_at"`
	UpdatedAt   string            `json:"updated_at"`
}

type articleCategoryResponse struct {
	Slug string            `json:"slug"`
	Name map[string]string `json:"name"`
}

func newCategoryHandler(pool *pgxpool.Pool) *categoryHandler {
	return &categoryHandler{pool: pool}
}

func defaultCategoryUUID() pgtype.UUID {
	var id pgtype.UUID
	_ = id.Scan(uncategorizedCategoryID)
	return id
}

func (h *categoryHandler) list(w http.ResponseWriter, r *http.Request) {
	categories, err := db.New(h.pool).ListCategories(r.Context())
	if err != nil {
		log.Printf("list categories failed: %v", err)
		writeError(w, http.StatusInternalServerError, "categories-list-failed")
		return
	}

	response := make([]categoryResponse, 0, len(categories))
	for _, category := range categories {
		item, err := toCategoryResponse(category)
		if err != nil {
			log.Printf("decode category %q failed: %v", category.Slug, err)
			writeError(w, http.StatusInternalServerError, "categories-list-failed")
			return
		}
		response = append(response, item)
	}
	writeJSON(w, http.StatusOK, "categories-listed", response)
}

func (h *categoryHandler) getAdmin(w http.ResponseWriter, r *http.Request) {
	category, err := db.New(h.pool).GetCategoryBySlug(r.Context(), chi.URLParam(r, "slug"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "category-not-found")
		return
	}
	if err != nil {
		log.Printf("get admin category failed: %v", err)
		writeError(w, http.StatusInternalServerError, "category-get-failed")
		return
	}
	response, err := toCategoryResponse(category)
	if err != nil {
		log.Printf("decode category %q failed: %v", category.Slug, err)
		writeError(w, http.StatusInternalServerError, "category-get-failed")
		return
	}
	writeJSON(w, http.StatusOK, "category-retrieved", response)
}

func (h *categoryHandler) create(w http.ResponseWriter, r *http.Request) {
	var request categoryRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid-request")
		return
	}
	params, ok := validateCategoryRequest(w, request)
	if !ok {
		return
	}

	category, err := db.New(h.pool).CreateCategory(r.Context(), params)
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "category-slug-conflict")
		return
	}
	if err != nil {
		log.Printf("create category failed: %v", err)
		writeError(w, http.StatusInternalServerError, "category-create-failed")
		return
	}

	response, err := toCategoryResponse(category)
	if err != nil {
		log.Printf("decode created category %q failed: %v", category.Slug, err)
		writeError(w, http.StatusInternalServerError, "category-create-failed")
		return
	}
	writeJSON(w, http.StatusCreated, "category-created", response)
}

func (h *categoryHandler) update(w http.ResponseWriter, r *http.Request) {
	oldSlug := chi.URLParam(r, "slug")
	patch, ok := decodePatch(w, r, 64<<10,
		map[string]struct{}{
			"slug": {}, "name": {}, "description": {}, "sort_order": {},
		},
		map[string]struct{}{
			"description": {},
		},
	)
	if !ok {
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		log.Printf("begin category update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "category-update-failed")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	queries := db.New(tx)
	current, err := queries.GetCategoryForUpdate(r.Context(), oldSlug)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "category-not-found")
		return
	}
	if err != nil {
		log.Printf("get category before update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "category-update-failed")
		return
	}

	request, err := categoryToRequest(current)
	if err != nil {
		log.Printf("decode category before update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "category-update-failed")
		return
	}
	merged, err := mergePatch(request, patch)
	if err != nil {
		log.Printf("merge category patch failed: %v", err)
		writeError(w, http.StatusInternalServerError, "category-update-failed")
		return
	}
	if err := json.Unmarshal(merged, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid-request")
		return
	}

	params, ok := validateCategoryRequest(w, request)
	if !ok {
		return
	}
	if current.ID == defaultCategoryUUID() && params.Slug != uncategorizedCategorySlug {
		writeError(w, http.StatusConflict, "default-category-protected")
		return
	}

	category, err := queries.UpdateCategory(r.Context(), db.UpdateCategoryParams{
		Slug:        oldSlug,
		Slug_2:      params.Slug,
		Name:        params.Name,
		Description: params.Description,
		SortOrder:   params.SortOrder,
	})
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "category-slug-conflict")
		return
	}
	if err != nil {
		log.Printf("update category failed: %v", err)
		writeError(w, http.StatusInternalServerError, "category-update-failed")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		log.Printf("commit category update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "category-update-failed")
		return
	}

	response, err := toCategoryResponse(category)
	if err != nil {
		log.Printf("decode updated category %q failed: %v", category.Slug, err)
		writeError(w, http.StatusInternalServerError, "category-update-failed")
		return
	}
	writeJSON(w, http.StatusOK, "category-updated", response)
}

func (h *categoryHandler) delete(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		log.Printf("begin category delete failed: %v", err)
		writeError(w, http.StatusInternalServerError, "category-delete-failed")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	queries := db.New(tx)
	category, err := queries.GetCategoryForUpdate(r.Context(), slug)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "category-not-found")
		return
	}
	if err != nil {
		log.Printf("get category before delete failed: %v", err)
		writeError(w, http.StatusInternalServerError, "category-delete-failed")
		return
	}
	if category.ID == defaultCategoryUUID() || category.Slug == uncategorizedCategorySlug {
		writeError(w, http.StatusConflict, "default-category-protected")
		return
	}

	if err := queries.ReassignArticleCategory(r.Context(), db.ReassignArticleCategoryParams{
		FromCategoryID: category.ID,
		ToCategoryID:   defaultCategoryUUID(),
	}); err != nil {
		log.Printf("reassign articles from category %q failed: %v", category.Slug, err)
		writeError(w, http.StatusInternalServerError, "category-delete-failed")
		return
	}

	rows, err := queries.DeleteCategoryByID(r.Context(), category.ID)
	if err != nil {
		log.Printf("delete category %q failed: %v", category.Slug, err)
		writeError(w, http.StatusInternalServerError, "category-delete-failed")
		return
	}
	if rows == 0 {
		writeError(w, http.StatusNotFound, "category-not-found")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		log.Printf("commit category delete failed: %v", err)
		writeError(w, http.StatusInternalServerError, "category-delete-failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func validateCategoryRequest(w http.ResponseWriter, request categoryRequest) (db.CreateCategoryParams, bool) {
	request.Slug = strings.ToLower(strings.TrimSpace(request.Slug))
	if !slugPattern.MatchString(request.Slug) {
		writeError(w, http.StatusBadRequest, "invalid-slug")
		return db.CreateCategoryParams{}, false
	}
	if !validI18n(request.Name) {
		writeError(w, http.StatusBadRequest, "invalid-name")
		return db.CreateCategoryParams{}, false
	}
	if request.Description != nil && !validI18n(request.Description) {
		writeError(w, http.StatusBadRequest, "invalid-description")
		return db.CreateCategoryParams{}, false
	}

	name, _ := json.Marshal(request.Name)
	var description []byte
	if request.Description != nil {
		description, _ = json.Marshal(request.Description)
	}

	return db.CreateCategoryParams{
		Slug:        request.Slug,
		Name:        name,
		Description: description,
		SortOrder:   request.SortOrder,
	}, true
}

func categoryToRequest(category db.Category) (categoryRequest, error) {
	request := categoryRequest{
		Slug:      category.Slug,
		SortOrder: category.SortOrder,
	}
	if err := json.Unmarshal(category.Name, &request.Name); err != nil {
		return categoryRequest{}, err
	}
	if len(category.Description) > 0 {
		if err := json.Unmarshal(category.Description, &request.Description); err != nil {
			return categoryRequest{}, err
		}
	}
	return request, nil
}

func toCategoryResponse(category db.Category) (categoryResponse, error) {
	response := categoryResponse{
		ID:        category.ID.String(),
		Slug:      category.Slug,
		SortOrder: category.SortOrder,
	}
	if err := json.Unmarshal(category.Name, &response.Name); err != nil {
		return categoryResponse{}, err
	}
	if len(category.Description) > 0 {
		if err := json.Unmarshal(category.Description, &response.Description); err != nil {
			return categoryResponse{}, err
		}
	}
	if category.CreatedAt.Valid {
		response.CreatedAt = category.CreatedAt.Time.UTC().Format(time.RFC3339)
	}
	if category.UpdatedAt.Valid {
		response.UpdatedAt = category.UpdatedAt.Time.UTC().Format(time.RFC3339)
	}
	return response, nil
}

func toArticleCategoryResponse(category db.Category) (articleCategoryResponse, error) {
	var name map[string]string
	if err := json.Unmarshal(category.Name, &name); err != nil {
		return articleCategoryResponse{}, err
	}
	return articleCategoryResponse{
		Slug: category.Slug,
		Name: name,
	}, nil
}
