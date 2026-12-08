package http

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/awiligar/api-ajarai/internal/db"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const academyProgressRequestLimit = 1 << 20

type academyProgressRequest struct {
	State json.RawMessage `json:"state"`
}

type academyProgressResponse struct {
	ArticleID string          `json:"article_id"`
	State     json.RawMessage `json:"state"`
	UpdatedAt *string         `json:"updated_at"`
}

func (h *articleHandler) getAcademyProgress(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "auth-identity-missing")
		return
	}
	article, ok := h.academyProgressArticle(w, r, userID)
	if !ok {
		return
	}

	row, err := db.New(h.pool).GetAcademyProgress(r.Context(), db.GetAcademyProgressParams{
		UserID: userID, ArticleID: article.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusOK, "academy-progress-retrieved", academyProgressResponse{
			ArticleID: article.ID.String(),
			State:     json.RawMessage(`{}`),
		})
		return
	}
	if err != nil {
		log.Printf("get academy progress failed: %v", err)
		writeError(w, http.StatusInternalServerError, "academy-progress-get-failed")
		return
	}
	updatedAt := row.UpdatedAt.Time.UTC().Format(time.RFC3339)
	writeJSON(w, http.StatusOK, "academy-progress-retrieved", academyProgressResponse{
		ArticleID: article.ID.String(),
		State:     row.State,
		UpdatedAt: &updatedAt,
	})
}

func (h *articleHandler) saveAcademyProgress(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "auth-identity-missing")
		return
	}
	article, ok := h.academyProgressArticle(w, r, userID)
	if !ok {
		return
	}

	var request academyProgressRequest
	if err := decodeJSONLimit(w, r, &request, academyProgressRequestLimit); err != nil {
		writeError(w, http.StatusBadRequest, "invalid-request")
		return
	}
	state, ok := validateAcademyProgressState(request.State)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid-progress-state")
		return
	}

	row, err := db.New(h.pool).UpsertAcademyProgress(r.Context(), db.UpsertAcademyProgressParams{
		UserID: userID, ArticleID: article.ID, State: state,
	})
	if err != nil {
		log.Printf("save academy progress failed: %v", err)
		writeError(w, http.StatusInternalServerError, "academy-progress-save-failed")
		return
	}
	updatedAt := row.UpdatedAt.Time.UTC().Format(time.RFC3339)
	writeJSON(w, http.StatusOK, "academy-progress-saved", academyProgressResponse{
		ArticleID: article.ID.String(),
		State:     row.State,
		UpdatedAt: &updatedAt,
	})
}

func (h *articleHandler) academyProgressArticle(w http.ResponseWriter, r *http.Request, userID pgtype.UUID) (db.Article, bool) {
	article, err := db.New(h.pool).GetPublicArticleByKindAndSlug(r.Context(), db.GetPublicArticleByKindAndSlugParams{
		Kind: "academy",
		Slug: chi.URLParam(r, "slug"),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "article-not-found")
		return db.Article{}, false
	}
	if err != nil {
		log.Printf("get academy article for progress failed: %v", err)
		writeError(w, http.StatusInternalServerError, "academy-progress-article-failed")
		return db.Article{}, false
	}
	if article.Access == "plus" {
		_, err := db.New(h.pool).GetActiveMembership(r.Context(), userID)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusForbidden, "plus-membership-required")
			return db.Article{}, false
		}
		if err != nil {
			log.Printf("check academy progress membership failed: %v", err)
			writeError(w, http.StatusInternalServerError, "academy-progress-article-failed")
			return db.Article{}, false
		}
	}
	return article, true
}

func validateAcademyProgressState(raw json.RawMessage) ([]byte, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || !json.Valid(trimmed) {
		return nil, false
	}
	var state map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &state); err != nil || state == nil {
		return nil, false
	}
	return trimmed, true
}
