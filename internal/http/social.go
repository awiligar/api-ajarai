package http

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/awiligar/api-ajarai/internal/db"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type socialHandler struct {
	pool *pgxpool.Pool
}

type reviewRequest struct {
	Rating int16   `json:"rating"`
	Body   *string `json:"body"`
}

type reviewResponse struct {
	ID         string  `json:"id"`
	UserID     string  `json:"user_id"`
	Rating     int16   `json:"rating"`
	Body       *string `json:"body"`
	AuthorName *string `json:"author_name"`
	CreatedAt  string  `json:"created_at"`
	UpdatedAt  string  `json:"updated_at"`
}

type reviewListResponse struct {
	AverageRating float64          `json:"average_rating"`
	ReviewCount   int64            `json:"review_count"`
	Items         []reviewResponse `json:"items"`
}

type commentRequest struct {
	Body     string  `json:"body"`
	ParentID *string `json:"parent_id"`
}

type commentResponse struct {
	ID         string  `json:"id"`
	ArticleID  string  `json:"article_id"`
	UserID     *string `json:"user_id"`
	ParentID   *string `json:"parent_id"`
	Body       string  `json:"body"`
	AuthorName *string `json:"author_name"`
	CreatedAt  string  `json:"created_at"`
	UpdatedAt  string  `json:"updated_at"`
}

func newSocialHandler(pool *pgxpool.Pool) *socialHandler {
	return &socialHandler{pool: pool}
}

func requireAuthenticatedUser(pool *pgxpool.Pool) func(http.Handler) http.Handler {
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
				log.Printf("get authenticated user failed: %v", err)
				writeError(w, http.StatusInternalServerError, "could not authorize request")
				return
			}

			ctx := context.WithValue(r.Context(), authenticatedUserIDKey{}, user.ID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func (h *socialHandler) listArticleReviews(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		article, ok := h.publicArticle(w, r, kind)
		if !ok {
			return
		}
		h.writeArticleReviews(w, r, article.ID)
	}
}

func (h *socialHandler) upsertArticleReview(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		article, ok := h.publicArticle(w, r, kind)
		if !ok {
			return
		}
		userID, ok := authenticatedUserID(r.Context())
		if !ok {
			writeError(w, http.StatusInternalServerError, "authenticated identity missing")
			return
		}

		var request reviewRequest
		if err := decodeJSON(w, r, &request); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request")
			return
		}
		body, ok := validateReview(w, request)
		if !ok {
			return
		}

		review, err := db.New(h.pool).UpsertArticleReview(r.Context(), db.UpsertArticleReviewParams{
			UserID: userID, ArticleID: article.ID, Rating: request.Rating, Body: body,
		})
		if err != nil {
			log.Printf("upsert article review failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not save review")
			return
		}
		writeJSON(w, http.StatusOK, reviewUpsertResponse(review.ID, review.UserID, review.Rating, review.Body, review.CreatedAt, review.UpdatedAt))
	}
}

func (h *socialHandler) deleteArticleReview(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		article, ok := h.publicArticle(w, r, kind)
		if !ok {
			return
		}
		userID, ok := authenticatedUserID(r.Context())
		if !ok {
			writeError(w, http.StatusInternalServerError, "authenticated identity missing")
			return
		}
		if _, err := db.New(h.pool).DeleteArticleReview(r.Context(), db.DeleteArticleReviewParams{
			ArticleID: article.ID, UserID: userID,
		}); err != nil {
			log.Printf("delete article review failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not delete review")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *socialHandler) listPlatformReviews(w http.ResponseWriter, r *http.Request) {
	platform, err := db.New(h.pool).GetActivePlatformBySlug(r.Context(), chi.URLParam(r, "slug"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "platform not found")
		return
	}
	if err != nil {
		log.Printf("get platform for reviews failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not get platform reviews")
		return
	}

	reviews, err := db.New(h.pool).ListPlatformReviews(r.Context(), platform.ID)
	if err != nil {
		log.Printf("list platform reviews failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not get platform reviews")
		return
	}
	summary, err := db.New(h.pool).GetPlatformReviewSummary(r.Context(), platform.ID)
	if err != nil {
		log.Printf("get platform review summary failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not get platform reviews")
		return
	}

	items := make([]reviewResponse, 0, len(reviews))
	for _, review := range reviews {
		items = append(items, reviewResponseFromPlatform(review))
	}
	writeJSON(w, http.StatusOK, reviewListResponse{AverageRating: summary.AverageRating, ReviewCount: summary.ReviewCount, Items: items})
}

func (h *socialHandler) upsertPlatformReview(w http.ResponseWriter, r *http.Request) {
	platform, err := db.New(h.pool).GetActivePlatformBySlug(r.Context(), chi.URLParam(r, "slug"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "platform not found")
		return
	}
	if err != nil {
		log.Printf("get platform for review failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not save review")
		return
	}
	userID, ok := authenticatedUserID(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "authenticated identity missing")
		return
	}

	var request reviewRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	body, ok := validateReview(w, request)
	if !ok {
		return
	}

	review, err := db.New(h.pool).UpsertPlatformReview(r.Context(), db.UpsertPlatformReviewParams{
		UserID: userID, PlatformID: platform.ID, Rating: request.Rating, Body: body,
	})
	if err != nil {
		log.Printf("upsert platform review failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not save review")
		return
	}
	writeJSON(w, http.StatusOK, reviewUpsertResponse(review.ID, review.UserID, review.Rating, review.Body, review.CreatedAt, review.UpdatedAt))
}

func (h *socialHandler) deletePlatformReview(w http.ResponseWriter, r *http.Request) {
	platform, err := db.New(h.pool).GetActivePlatformBySlug(r.Context(), chi.URLParam(r, "slug"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "platform not found")
		return
	}
	if err != nil {
		log.Printf("get platform for review failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not delete review")
		return
	}
	userID, ok := authenticatedUserID(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "authenticated identity missing")
		return
	}
	if _, err := db.New(h.pool).DeletePlatformReview(r.Context(), db.DeletePlatformReviewParams{
		PlatformID: platform.ID, UserID: userID,
	}); err != nil {
		log.Printf("delete platform review failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not delete review")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *socialHandler) listArticleComments(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		article, ok := h.publicArticle(w, r, kind)
		if !ok {
			return
		}
		comments, err := db.New(h.pool).ListArticleComments(r.Context(), article.ID)
		if err != nil {
			log.Printf("list article comments failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not list comments")
			return
		}
		response := make([]commentResponse, 0, len(comments))
		for _, comment := range comments {
			response = append(response, commentResponseFromRow(comment))
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func (h *socialHandler) createArticleComment(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		article, ok := h.publicArticle(w, r, kind)
		if !ok {
			return
		}
		userID, ok := authenticatedUserID(r.Context())
		if !ok {
			writeError(w, http.StatusInternalServerError, "authenticated identity missing")
			return
		}

		var request commentRequest
		if err := decodeJSON(w, r, &request); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request")
			return
		}
		request.Body = strings.TrimSpace(request.Body)
		if len([]rune(request.Body)) < 1 || len([]rune(request.Body)) > 2000 {
			writeError(w, http.StatusBadRequest, "body must be between 1 and 2000 characters")
			return
		}

		var parentID pgtype.UUID
		if request.ParentID != nil {
			if err := parentID.Scan(strings.TrimSpace(*request.ParentID)); err != nil {
				writeError(w, http.StatusBadRequest, "invalid parent_id")
				return
			}
			if _, err := db.New(h.pool).GetArticleCommentParent(r.Context(), db.GetArticleCommentParentParams{
				ID: parentID, ArticleID: article.ID,
			}); errors.Is(err, pgx.ErrNoRows) {
				writeError(w, http.StatusBadRequest, "parent_id is invalid")
				return
			} else if err != nil {
				log.Printf("get comment parent failed: %v", err)
				writeError(w, http.StatusInternalServerError, "could not create comment")
				return
			}
		}

		comment, err := db.New(h.pool).CreateArticleComment(r.Context(), db.CreateArticleCommentParams{
			ArticleID: article.ID, UserID: userID, ParentID: parentID, Body: request.Body,
		})
		if err != nil {
			log.Printf("create article comment failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not create comment")
			return
		}
		writeJSON(w, http.StatusCreated, commentResponseFromComment(comment, nil))
	}
}

func (h *socialHandler) updateArticleComment(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		article, ok := h.publicArticle(w, r, kind)
		if !ok {
			return
		}
		userID, ok := authenticatedUserID(r.Context())
		if !ok {
			writeError(w, http.StatusInternalServerError, "authenticated identity missing")
			return
		}
		var request struct {
			Body string `json:"body"`
		}
		if err := decodeJSON(w, r, &request); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request")
			return
		}
		request.Body = strings.TrimSpace(request.Body)
		if len([]rune(request.Body)) < 1 || len([]rune(request.Body)) > 2000 {
			writeError(w, http.StatusBadRequest, "body must be between 1 and 2000 characters")
			return
		}
		var commentID pgtype.UUID
		if err := commentID.Scan(chi.URLParam(r, "commentID")); err != nil {
			writeError(w, http.StatusBadRequest, "invalid comment id")
			return
		}
		comment, err := db.New(h.pool).UpdateArticleComment(r.Context(), db.UpdateArticleCommentParams{
			ID: commentID, ArticleID: article.ID, Body: request.Body, UserID: userID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "comment not found")
			return
		}
		if err != nil {
			log.Printf("update article comment failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not update comment")
			return
		}
		writeJSON(w, http.StatusOK, commentResponseFromComment(comment, nil))
	}
}

func (h *socialHandler) deleteArticleComment(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		article, ok := h.publicArticle(w, r, kind)
		if !ok {
			return
		}
		userID, ok := authenticatedUserID(r.Context())
		if !ok {
			writeError(w, http.StatusInternalServerError, "authenticated identity missing")
			return
		}
		var commentID pgtype.UUID
		if err := commentID.Scan(chi.URLParam(r, "commentID")); err != nil {
			writeError(w, http.StatusBadRequest, "invalid comment id")
			return
		}
		rows, err := db.New(h.pool).DeleteArticleComment(r.Context(), db.DeleteArticleCommentParams{
			ID: commentID, ArticleID: article.ID, UserID: userID,
		})
		if err != nil {
			log.Printf("delete article comment failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not delete comment")
			return
		}
		if rows == 0 {
			writeError(w, http.StatusNotFound, "comment not found")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *socialHandler) publicArticle(w http.ResponseWriter, r *http.Request, kind string) (db.Article, bool) {
	article, err := db.New(h.pool).GetPublicArticleByKindAndSlug(r.Context(), db.GetPublicArticleByKindAndSlugParams{
		Kind: kind, Slug: chi.URLParam(r, "slug"),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "article not found")
		return db.Article{}, false
	}
	if err != nil {
		log.Printf("get public article for social endpoint failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not get article")
		return db.Article{}, false
	}
	return article, true
}

func (h *socialHandler) writeArticleReviews(w http.ResponseWriter, r *http.Request, articleID pgtype.UUID) {
	reviews, err := db.New(h.pool).ListArticleReviews(r.Context(), articleID)
	if err != nil {
		log.Printf("list article reviews failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not get article reviews")
		return
	}
	summary, err := db.New(h.pool).GetArticleReviewSummary(r.Context(), articleID)
	if err != nil {
		log.Printf("get article review summary failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not get article reviews")
		return
	}
	items := make([]reviewResponse, 0, len(reviews))
	for _, review := range reviews {
		items = append(items, reviewResponseFromArticle(review))
	}
	writeJSON(w, http.StatusOK, reviewListResponse{AverageRating: summary.AverageRating, ReviewCount: summary.ReviewCount, Items: items})
}

func validateReview(w http.ResponseWriter, request reviewRequest) (pgtype.Text, bool) {
	if request.Rating < 1 || request.Rating > 5 {
		writeError(w, http.StatusBadRequest, "rating must be between 1 and 5")
		return pgtype.Text{}, false
	}
	if request.Body != nil {
		body := strings.TrimSpace(*request.Body)
		if len([]rune(body)) > 2000 {
			writeError(w, http.StatusBadRequest, "body must be at most 2000 characters")
			return pgtype.Text{}, false
		}
		if body == "" {
			return pgtype.Text{}, true
		}
		return pgtype.Text{String: body, Valid: true}, true
	}
	return pgtype.Text{}, true
}

func reviewUpsertResponse(id, userID pgtype.UUID, rating int16, body pgtype.Text, createdAt, updatedAt pgtype.Timestamptz) reviewResponse {
	var bodyValue *string
	if body.Valid {
		value := body.String
		bodyValue = &value
	}
	return reviewResponse{
		ID: id.String(), UserID: userID.String(), Rating: rating, Body: bodyValue,
		CreatedAt: createdAt.Time.UTC().Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt: updatedAt.Time.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
}

func reviewResponseFromArticle(review db.ListArticleReviewsRow) reviewResponse {
	var body *string
	if review.Body.Valid {
		value := review.Body.String
		body = &value
	}
	var authorName *string
	if review.DisplayName.Valid {
		value := review.DisplayName.String
		authorName = &value
	}
	return reviewResponse{
		ID: review.ID.String(), UserID: review.UserID.String(), Rating: review.Rating, Body: body,
		AuthorName: authorName, CreatedAt: review.CreatedAt.Time.UTC().Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt: review.UpdatedAt.Time.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
}

func reviewResponseFromPlatform(review db.ListPlatformReviewsRow) reviewResponse {
	var body *string
	if review.Body.Valid {
		value := review.Body.String
		body = &value
	}
	var authorName *string
	if review.DisplayName.Valid {
		value := review.DisplayName.String
		authorName = &value
	}
	return reviewResponse{
		ID: review.ID.String(), UserID: review.UserID.String(), Rating: review.Rating, Body: body,
		AuthorName: authorName, CreatedAt: review.CreatedAt.Time.UTC().Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt: review.UpdatedAt.Time.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
}

func commentResponseFromRow(comment db.ListArticleCommentsRow) commentResponse {
	var userID *string
	if comment.UserID.Valid {
		value := comment.UserID.String()
		userID = &value
	}
	var parentID *string
	if comment.ParentID.Valid {
		value := comment.ParentID.String()
		parentID = &value
	}
	var authorName *string
	if comment.DisplayName.Valid {
		value := comment.DisplayName.String
		authorName = &value
	}
	return commentResponse{
		ID: comment.ID.String(), ArticleID: comment.ArticleID.String(), UserID: userID, ParentID: parentID,
		Body: comment.Body, AuthorName: authorName,
		CreatedAt: comment.CreatedAt.Time.UTC().Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt: comment.UpdatedAt.Time.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
}

func commentResponseFromComment(comment db.Comment, authorName *string) commentResponse {
	var userID *string
	if comment.UserID.Valid {
		value := comment.UserID.String()
		userID = &value
	}
	var parentID *string
	if comment.ParentID.Valid {
		value := comment.ParentID.String()
		parentID = &value
	}
	return commentResponse{
		ID: comment.ID.String(), ArticleID: comment.ArticleID.String(), UserID: userID, ParentID: parentID,
		Body: comment.Body, AuthorName: authorName,
		CreatedAt: comment.CreatedAt.Time.UTC().Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt: comment.UpdatedAt.Time.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
}
