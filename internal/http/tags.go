package http

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/awiligar/api-ajarai/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

type tagHandler struct {
	pool *pgxpool.Pool
}

type tagRequest struct {
	Slug string `json:"slug"`
	Name I18n   `json:"name"`
}

type tagResponse struct {
	Slug      string `json:"slug"`
	Name      I18n   `json:"name"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type jobTagResponse struct {
	Slug string `json:"slug"`
	Name I18n   `json:"name"`
}

func newTagHandler(pool *pgxpool.Pool) *tagHandler {
	return &tagHandler{pool: pool}
}

func (h *tagHandler) listAdmin(w http.ResponseWriter, r *http.Request) {
	tags, err := db.New(h.pool).ListTags(r.Context())
	if err != nil {
		log.Printf("list tags failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not list tags")
		return
	}
	h.writeList(w, tags)
}

func (h *tagHandler) listPublic(w http.ResponseWriter, r *http.Request) {
	tags, err := db.New(h.pool).ListPublicTags(r.Context())
	if err != nil {
		log.Printf("list public tags failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not list tags")
		return
	}
	h.writeList(w, tags)
}

func (h *tagHandler) writeList(w http.ResponseWriter, tags []db.Tag) {
	response := make([]tagResponse, 0, len(tags))
	for _, tag := range tags {
		item, err := toTagResponse(tag)
		if err != nil {
			log.Printf("decode tag %q failed: %v", tag.Slug, err)
			writeError(w, http.StatusInternalServerError, "could not list tags")
			return
		}
		response = append(response, item)
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *tagHandler) create(w http.ResponseWriter, r *http.Request) {
	var request tagRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}

	request.Slug = strings.ToLower(strings.TrimSpace(request.Slug))
	if !slugPattern.MatchString(request.Slug) {
		writeError(w, http.StatusBadRequest, "invalid slug")
		return
	}
	if !request.Name.valid() {
		writeError(w, http.StatusBadRequest, "name must contain non-empty id and en")
		return
	}

	name, err := json.Marshal(request.Name)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid name")
		return
	}
	tag, err := db.New(h.pool).CreateTag(r.Context(), db.CreateTagParams{
		Slug: request.Slug,
		Name: name,
	})
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "tag slug already exists")
		return
	}
	if err != nil {
		log.Printf("create tag failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not create tag")
		return
	}

	response, err := toTagResponse(tag)
	if err != nil {
		log.Printf("decode created tag %q failed: %v", tag.Slug, err)
		writeError(w, http.StatusInternalServerError, "could not create tag")
		return
	}
	writeJSON(w, http.StatusCreated, response)
}

func toTagResponse(tag db.Tag) (tagResponse, error) {
	var name I18n
	if err := json.Unmarshal(tag.Name, &name); err != nil {
		return tagResponse{}, err
	}
	if !name.valid() {
		return tagResponse{}, errors.New("tag name must contain non-empty id and en")
	}
	response := tagResponse{
		Slug: tag.Slug,
		Name: name,
	}
	if tag.CreatedAt.Valid {
		response.CreatedAt = tag.CreatedAt.Time.UTC().Format(time.RFC3339)
	}
	if tag.UpdatedAt.Valid {
		response.UpdatedAt = tag.UpdatedAt.Time.UTC().Format(time.RFC3339)
	}
	return response, nil
}

func toJobTagResponse(slug string, rawName []byte) (jobTagResponse, error) {
	var name I18n
	if err := json.Unmarshal(rawName, &name); err != nil {
		return jobTagResponse{}, err
	}
	if !name.valid() {
		return jobTagResponse{}, errors.New("tag name must contain non-empty id and en")
	}
	return jobTagResponse{Slug: slug, Name: name}, nil
}

func normalizeTagSlugs(values []string) []string {
	if values == nil {
		return []string{}
	}
	result := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func validateTagSlugs(
	ctx context.Context,
	w http.ResponseWriter,
	queries db.Querier,
	slugs []string,
) bool {
	if len(slugs) == 0 {
		return true
	}
	found, err := queries.GetTagsBySlugs(ctx, slugs)
	if err != nil {
		log.Printf("validate tag slugs failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not validate tags")
		return false
	}
	if len(found) != len(slugs) {
		writeError(w, http.StatusBadRequest, "tags contains an unknown tag")
		return false
	}
	return true
}
