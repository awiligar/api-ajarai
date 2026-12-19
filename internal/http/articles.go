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
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type articleHandler struct {
	pool *pgxpool.Pool
}

type articleRequest struct {
	Type             string            `json:"type"`
	SchemaVersion    string            `json:"schema_version"`
	Slug             string            `json:"slug"`
	Title            map[string]string `json:"title"`
	Summary          map[string]string `json:"summary"`
	Description      map[string]string `json:"description"`
	CoverURL         *string           `json:"cover_url"`
	YoutubeID        *string           `json:"youtube_id"`
	BodyMD           map[string]string `json:"body_md"`
	Blocks           json.RawMessage   `json:"blocks"`
	EstimatedMinutes int32             `json:"estimated_minutes"`
	Tags             []string          `json:"tags"`
	Difficulty       string            `json:"difficulty"`
	ShowProgress     *bool             `json:"show_progress"`
	AllowInteraction *bool             `json:"allow_interaction"`
	Excerpt          map[string]string `json:"excerpt"`
	PlatformID       *string           `json:"platform_id"`
	Category         string            `json:"category"`
	Status           string            `json:"status"`
	IsFeatured       bool              `json:"is_featured"`
	SortOrder        int32             `json:"sort_order"`
	PublishedAt      *time.Time        `json:"published_at"`
	Access           string            `json:"access"`
}

type articleResponse struct {
	Type             string                  `json:"type,omitempty"`
	SchemaVersion    string                  `json:"schema_version,omitempty"`
	ID               string                  `json:"id"`
	Kind             string                  `json:"kind"`
	Slug             string                  `json:"slug"`
	Title            map[string]string       `json:"title"`
	Summary          map[string]string       `json:"summary"`
	Description      map[string]string       `json:"description,omitempty"`
	CoverURL         *string                 `json:"cover_url"`
	YoutubeID        *string                 `json:"youtube_id"`
	BodyMD           map[string]string       `json:"body_md,omitempty"`
	Blocks           *[]map[string]any       `json:"blocks,omitempty"`
	EstimatedMinutes *int32                  `json:"estimated_minutes,omitempty"`
	Tags             []string                `json:"tags,omitempty"`
	Difficulty       *string                 `json:"difficulty,omitempty"`
	ShowProgress     *bool                   `json:"show_progress,omitempty"`
	AllowInteraction *bool                   `json:"allow_interaction,omitempty"`
	Excerpt          map[string]string       `json:"excerpt,omitempty"`
	PlatformID       *string                 `json:"platform_id"`
	Category         articleCategoryResponse `json:"category"`
	Status           string                  `json:"status"`
	IsFeatured       bool                    `json:"is_featured"`
	SortOrder        int32                   `json:"sort_order"`
	PublishedAt      *string                 `json:"published_at"`
	AuthorID         *string                 `json:"author_id"`
	Access           string                  `json:"access"`
	CreatedAt        string                  `json:"created_at"`
	UpdatedAt        string                  `json:"updated_at"`
	ContentTruncated bool                    `json:"content_truncated"`
}

func newArticleHandler(pool *pgxpool.Pool) *articleHandler {
	return &articleHandler{pool: pool}
}

func (h *articleHandler) listPublic(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		categorySlug := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("category")))
		if categorySlug != "" && !slugPattern.MatchString(categorySlug) {
			writeError(w, http.StatusBadRequest, "invalid-category")
			return
		}
		queries := db.New(h.pool)
		articles, err := queries.ListPublicArticles(r.Context(), db.ListPublicArticlesParams{
			Kind:         kind,
			CategorySlug: categorySlug,
		})
		if err != nil {
			log.Printf("list public articles failed: %v", err)
			writeError(w, http.StatusInternalServerError, "articles-list-failed")
			return
		}
		categoriesByID, err := articleCategoriesByID(r.Context(), queries, articles)
		if err != nil {
			log.Printf("list article categories failed: %v", err)
			writeError(w, http.StatusInternalServerError, "articles-list-failed")
			return
		}
		isPlus := false
		for _, article := range articles {
			if article.Kind == "academy" && article.Access == "plus" {
				isPlus, err = h.currentUserPlusStatus(r)
				if err != nil {
					log.Printf("get current user membership failed: %v", err)
					writeError(w, http.StatusInternalServerError, "articles-list-failed")
					return
				}
				break
			}
		}

		response := make([]articleResponse, 0, len(articles))
		for _, article := range articles {
			response = append(response, toPublicArticleResponse(article, categoriesByID[article.CategoryID.String()], isPlus))
		}
		writeJSON(w, http.StatusOK, "articles-listed", response)
	}
}

func (h *articleHandler) getPublic(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		queries := db.New(h.pool)
		article, err := queries.GetPublicArticleByKindAndSlug(r.Context(), db.GetPublicArticleByKindAndSlugParams{
			Kind: kind,
			Slug: chi.URLParam(r, "slug"),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "article-not-found")
			return
		}
		if err != nil {
			log.Printf("get public article failed: %v", err)
			writeError(w, http.StatusInternalServerError, "article-get-failed")
			return
		}
		category, ok := articleCategoryByID(r.Context(), w, queries, article.CategoryID, "article-get-failed")
		if !ok {
			return
		}
		isPlus := false
		if article.Kind == "academy" && article.Access == "plus" {
			isPlus, err = h.currentUserPlusStatus(r)
			if err != nil {
				log.Printf("get current user membership failed: %v", err)
				writeError(w, http.StatusInternalServerError, "article-get-failed")
				return
			}
		}
		writeJSON(w, http.StatusOK, "article-retrieved", toPublicArticleResponse(article, category, isPlus))
	}
}

func (h *articleHandler) listAdmin(w http.ResponseWriter, r *http.Request) {
	kind := chi.URLParam(r, "kind")
	if kind == "" {
		kind = strings.ToLower(strings.TrimSpace(r.URL.Query().Get("kind")))
	}
	if kind != "" && kind != "blog" && kind != "academy" {
		writeError(w, http.StatusBadRequest, "invalid-kind")
		return
	}
	categorySlug := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("category")))
	if categorySlug != "" && !slugPattern.MatchString(categorySlug) {
		writeError(w, http.StatusBadRequest, "invalid-category")
		return
	}
	articles, err := db.New(h.pool).ListArticles(r.Context(), db.ListArticlesParams{
		Kind:         kind,
		CategorySlug: categorySlug,
	})
	if err != nil {
		log.Printf("list admin articles failed: %v", err)
		writeError(w, http.StatusInternalServerError, "articles-list-failed")
		return
	}
	h.writeList(w, r, articles)
}

func (h *articleHandler) getAdmin(w http.ResponseWriter, r *http.Request) {
	kind := chi.URLParam(r, "kind")
	queries := db.New(h.pool)
	article, err := queries.GetArticleByKindAndSlug(r.Context(), db.GetArticleByKindAndSlugParams{
		Kind: kind,
		Slug: chi.URLParam(r, "slug"),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "article-not-found")
		return
	}
	if err != nil {
		log.Printf("get admin article failed: %v", err)
		writeError(w, http.StatusInternalServerError, "article-get-failed")
		return
	}
	category, ok := articleCategoryByID(r.Context(), w, queries, article.CategoryID, "article-get-failed")
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, "article-retrieved", toArticleResponse(article, category))
}

func (h *articleHandler) create(w http.ResponseWriter, r *http.Request) {
	var request articleRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid-request")
		return
	}
	kind := chi.URLParam(r, "kind")
	params, categorySlug, ok := validateArticleRequest(w, kind, request)
	if !ok {
		return
	}
	queries := db.New(h.pool)
	category, categoryResp, ok := resolveArticleCategory(r.Context(), w, queries, categorySlug)
	if !ok {
		return
	}
	params.CategoryID = category.ID
	if !validateArticleAIVibeCheckBlocks(w, r, queries, kind, params.Status, params.Blocks) {
		return
	}

	authorID, ok := authenticatedUserID(r.Context())
	if !ok {
		log.Printf("admin identity missing from article creation context")
		writeError(w, http.StatusInternalServerError, "article-create-failed")
		return
	}
	params.AuthorID = authorID

	article, err := queries.CreateArticle(r.Context(), params)
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "article-slug-conflict")
		return
	}
	if isForeignKeyViolation(err) {
		writeError(w, http.StatusBadRequest, "invalid-platform-id")
		return
	}
	if err != nil {
		log.Printf("create article failed: %v", err)
		writeError(w, http.StatusInternalServerError, "article-create-failed")
		return
	}
	writeJSON(w, http.StatusCreated, "article-created", toArticleResponse(article, categoryResp))
}

func (h *articleHandler) update(w http.ResponseWriter, r *http.Request) {
	kind := chi.URLParam(r, "kind")
	oldSlug := chi.URLParam(r, "slug")
	patch, ok := decodePatch(w, r, 1<<20,
		map[string]struct{}{
			"slug": {}, "title": {}, "summary": {}, "cover_url": {}, "youtube_id": {},
			"body_md": {}, "blocks": {}, "platform_id": {}, "category": {}, "status": {},
			"is_featured": {}, "sort_order": {}, "published_at": {}, "access": {}, "schema_version": {},
			"description": {}, "estimated_minutes": {}, "tags": {}, "difficulty": {},
			"show_progress": {}, "allow_interaction": {}, "excerpt": {},
		},
		map[string]struct{}{
			"cover_url": {}, "youtube_id": {}, "platform_id": {}, "published_at": {}, "description": {}, "excerpt": {},
		},
	)
	if !ok {
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		log.Printf("begin article update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "article-update-failed")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	queries := db.New(tx)
	current, err := queries.GetArticleForUpdate(r.Context(), db.GetArticleForUpdateParams{Kind: kind, Slug: oldSlug})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "article-not-found")
		return
	}
	if err != nil {
		log.Printf("get article before update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "article-update-failed")
		return
	}
	currentCategory, err := queries.GetCategoryByID(r.Context(), current.CategoryID)
	if err != nil {
		log.Printf("get article category before update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "article-update-failed")
		return
	}
	request, err := articleToRequest(current, currentCategory)
	if err != nil {
		log.Printf("decode article before update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "article-update-failed")
		return
	}
	merged, err := mergePatch(request, patch)
	if err != nil {
		log.Printf("merge article patch failed: %v", err)
		writeError(w, http.StatusInternalServerError, "article-update-failed")
		return
	}
	if err := json.Unmarshal(merged, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid-request")
		return
	}
	params, categorySlug, ok := validateArticleRequest(w, kind, request)
	if !ok {
		return
	}
	category, categoryResp, ok := resolveArticleCategory(r.Context(), w, queries, categorySlug)
	if !ok {
		return
	}
	if !validateArticleAIVibeCheckBlocks(w, r, queries, kind, params.Status, params.Blocks) {
		return
	}
	article, err := queries.UpdateArticle(r.Context(), db.UpdateArticleParams{
		Kind:             kind,
		Slug:             oldSlug,
		Slug_2:           params.Slug,
		SchemaVersion:    params.SchemaVersion,
		Title:            params.Title,
		Summary:          params.Summary,
		Description:      params.Description,
		CoverUrl:         params.CoverUrl,
		YoutubeID:        params.YoutubeID,
		BodyMd:           params.BodyMd,
		Blocks:           params.Blocks,
		EstimatedMinutes: params.EstimatedMinutes,
		Tags:             params.Tags,
		Difficulty:       params.Difficulty,
		ShowProgress:     params.ShowProgress,
		AllowInteraction: params.AllowInteraction,
		Excerpt:          params.Excerpt,
		PlatformID:       params.PlatformID,
		CategoryID:       category.ID,
		Status:           params.Status,
		IsFeatured:       params.IsFeatured,
		SortOrder:        params.SortOrder,
		PublishedAt:      params.PublishedAt,
		Access:           params.Access,
	})
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "article-slug-conflict")
		return
	}
	if isForeignKeyViolation(err) {
		writeError(w, http.StatusBadRequest, "invalid-platform-id")
		return
	}
	if err != nil {
		log.Printf("update article failed: %v", err)
		writeError(w, http.StatusInternalServerError, "article-update-failed")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		log.Printf("commit article update failed: %v", err)
		writeError(w, http.StatusInternalServerError, "article-update-failed")
		return
	}
	writeJSON(w, http.StatusOK, "article-updated", toArticleResponse(article, categoryResp))
}

func (h *articleHandler) delete(w http.ResponseWriter, r *http.Request) {
	kind := chi.URLParam(r, "kind")
	slug := chi.URLParam(r, "slug")
	rows, err := db.New(h.pool).HideArticle(r.Context(), db.HideArticleParams{Kind: kind, Slug: slug})
	if err != nil {
		log.Printf("hide article failed: %v", err)
		writeError(w, http.StatusInternalServerError, "article-delete-failed")
		return
	}
	if rows == 0 {
		writeError(w, http.StatusNotFound, "article-not-found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *articleHandler) writeList(w http.ResponseWriter, r *http.Request, articles []db.Article) {
	categoriesByID, err := articleCategoriesByID(r.Context(), db.New(h.pool), articles)
	if err != nil {
		log.Printf("list article categories failed: %v", err)
		writeError(w, http.StatusInternalServerError, "articles-list-failed")
		return
	}
	response := make([]articleResponse, 0, len(articles))
	for _, article := range articles {
		response = append(response, toArticleResponse(article, categoriesByID[article.CategoryID.String()]))
	}
	writeJSON(w, http.StatusOK, "articles-listed", response)
}

func (h *articleHandler) currentUserPlusStatus(r *http.Request) (bool, error) {
	sessionToken, _ := sessionTokenFromRequest(r)
	if !validToken(sessionToken) {
		return false, nil
	}
	user, err := db.New(h.pool).GetUserBySessionTokenHash(r.Context(), hashToken(sessionToken))
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return user.IsPlus, nil
}

func validateArticleRequest(w http.ResponseWriter, kind string, request articleRequest) (db.CreateArticleParams, string, bool) {
	if kind != "blog" && kind != "academy" {
		writeError(w, http.StatusBadRequest, "invalid-kind")
		return db.CreateArticleParams{}, "", false
	}
	request.Slug = strings.ToLower(strings.TrimSpace(request.Slug))
	request.Category = strings.ToLower(strings.TrimSpace(request.Category))
	if request.Category == "" {
		request.Category = uncategorizedCategorySlug
	}
	request.Type = strings.TrimSpace(request.Type)
	request.SchemaVersion = strings.TrimSpace(request.SchemaVersion)
	request.Status = strings.ToLower(strings.TrimSpace(request.Status))
	request.Access = strings.ToLower(strings.TrimSpace(request.Access))
	request.Difficulty = strings.TrimSpace(request.Difficulty)
	if request.Status == "" {
		request.Status = "draft"
	}
	if request.Access == "" {
		request.Access = "free"
	}
	if request.SchemaVersion == "" {
		request.SchemaVersion = "1.0"
	}
	if kind == "academy" {
		if request.Type != "" && request.Type != "academy_article" {
			writeError(w, http.StatusBadRequest, "invalid-type")
			return db.CreateArticleParams{}, "", false
		}
		request.Type = "academy_article"
	}
	if !slugPattern.MatchString(request.Slug) {
		writeError(w, http.StatusBadRequest, "invalid-slug")
		return db.CreateArticleParams{}, "", false
	}
	if !slugPattern.MatchString(request.Category) {
		writeError(w, http.StatusBadRequest, "invalid-category")
		return db.CreateArticleParams{}, "", false
	}
	if len(request.SchemaVersion) > 32 {
		writeError(w, http.StatusBadRequest, "invalid-schema-version")
		return db.CreateArticleParams{}, "", false
	}
	if !validI18n(request.Title) {
		writeError(w, http.StatusBadRequest, "invalid-title")
		return db.CreateArticleParams{}, "", false
	}
	if !validI18n(request.Summary) {
		writeError(w, http.StatusBadRequest, "invalid-summary")
		return db.CreateArticleParams{}, "", false
	}
	if request.Excerpt != nil && !validI18n(request.Excerpt) {
		writeError(w, http.StatusBadRequest, "invalid-excerpt")
		return db.CreateArticleParams{}, "", false
	}
	if request.Description != nil && !validI18n(request.Description) {
		writeError(w, http.StatusBadRequest, "invalid-description")
		return db.CreateArticleParams{}, "", false
	}
	if request.EstimatedMinutes < 0 {
		writeError(w, http.StatusBadRequest, "invalid-estimated-minutes")
		return db.CreateArticleParams{}, "", false
	}
	for i := range request.Tags {
		request.Tags[i] = strings.TrimSpace(request.Tags[i])
		if request.Tags[i] == "" {
			writeError(w, http.StatusBadRequest, "invalid-tags")
			return db.CreateArticleParams{}, "", false
		}
	}
	if request.Tags == nil {
		request.Tags = []string{}
	}
	if request.Status != "draft" && request.Status != "published" && request.Status != "hidden" {
		writeError(w, http.StatusBadRequest, "invalid-status")
		return db.CreateArticleParams{}, "", false
	}
	if request.Access != "free" && request.Access != "plus" {
		writeError(w, http.StatusBadRequest, "invalid-access")
		return db.CreateArticleParams{}, "", false
	}
	if kind != "academy" && request.Access != "free" {
		writeError(w, http.StatusBadRequest, "invalid-access")
		return db.CreateArticleParams{}, "", false
	}

	var bodyMD []byte
	var blocks []byte
	if kind == "blog" {
		if !validI18n(request.BodyMD) {
			writeError(w, http.StatusBadRequest, "invalid-body-md")
			return db.CreateArticleParams{}, "", false
		}
		bodyMD, _ = json.Marshal(request.BodyMD)
	} else {
		if len(strings.TrimSpace(string(request.Blocks))) == 0 {
			writeError(w, http.StatusBadRequest, "blocks-required")
			return db.CreateArticleParams{}, "", false
		}
		var blockObjects []map[string]any
		if err := json.Unmarshal(request.Blocks, &blockObjects); err != nil || blockObjects == nil {
			writeError(w, http.StatusBadRequest, "invalid-blocks")
			return db.CreateArticleParams{}, "", false
		}
		blocks, _ = json.Marshal(blockObjects)
	}

	title, _ := json.Marshal(request.Title)
	summary, _ := json.Marshal(request.Summary)
	var excerpt []byte
	if request.Excerpt != nil {
		excerpt, _ = json.Marshal(request.Excerpt)
	}
	var description []byte
	if request.Description != nil {
		description, _ = json.Marshal(request.Description)
	}
	coverURL := textValue(request.CoverURL)
	youtubeID := textValue(request.YoutubeID)
	showProgress := true
	if request.ShowProgress != nil {
		showProgress = *request.ShowProgress
	}
	allowInteraction := true
	if request.AllowInteraction != nil {
		allowInteraction = *request.AllowInteraction
	}

	var platformID pgtype.UUID
	if request.PlatformID != nil {
		if err := platformID.Scan(strings.TrimSpace(*request.PlatformID)); err != nil {
			writeError(w, http.StatusBadRequest, "invalid-platform-id")
			return db.CreateArticleParams{}, "", false
		}
	}

	publishedAt := pgtype.Timestamptz{}
	if request.PublishedAt != nil {
		publishedAt = pgtype.Timestamptz{Time: *request.PublishedAt, Valid: true}
	} else if request.Status == "published" {
		publishedAt = pgtype.Timestamptz{Time: time.Now(), Valid: true}
	}

	return db.CreateArticleParams{
		Kind: kind, Slug: request.Slug, SchemaVersion: request.SchemaVersion,
		Title: title, Summary: summary, Description: description,
		CoverUrl: coverURL, YoutubeID: youtubeID, BodyMd: bodyMD, Blocks: blocks,
		EstimatedMinutes: request.EstimatedMinutes, Tags: request.Tags,
		Difficulty: request.Difficulty, ShowProgress: showProgress,
		AllowInteraction: allowInteraction, Excerpt: excerpt,
		PlatformID: platformID, Status: request.Status, IsFeatured: request.IsFeatured,
		SortOrder: request.SortOrder, PublishedAt: publishedAt, Access: request.Access,
	}, request.Category, true
}

func resolveArticleCategory(ctx context.Context, w http.ResponseWriter, queries db.Querier, slug string) (db.Category, articleCategoryResponse, bool) {
	category, err := queries.GetCategoryBySlug(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusBadRequest, "unknown-category")
		return db.Category{}, articleCategoryResponse{}, false
	}
	if err != nil {
		log.Printf("resolve article category %q failed: %v", slug, err)
		writeError(w, http.StatusInternalServerError, "category-validation-failed")
		return db.Category{}, articleCategoryResponse{}, false
	}
	resp, err := toArticleCategoryResponse(category)
	if err != nil {
		log.Printf("decode article category %q failed: %v", category.Slug, err)
		writeError(w, http.StatusInternalServerError, "category-validation-failed")
		return db.Category{}, articleCategoryResponse{}, false
	}
	return category, resp, true
}

func articleCategoryByID(ctx context.Context, w http.ResponseWriter, queries db.Querier, categoryID pgtype.UUID, errCode string) (articleCategoryResponse, bool) {
	category, err := queries.GetCategoryByID(ctx, categoryID)
	if err != nil {
		log.Printf("get article category failed: %v", err)
		writeError(w, http.StatusInternalServerError, errCode)
		return articleCategoryResponse{}, false
	}
	resp, err := toArticleCategoryResponse(category)
	if err != nil {
		log.Printf("decode article category %q failed: %v", category.Slug, err)
		writeError(w, http.StatusInternalServerError, errCode)
		return articleCategoryResponse{}, false
	}
	return resp, true
}

func articleCategoriesByID(ctx context.Context, queries db.Querier, articles []db.Article) (map[string]articleCategoryResponse, error) {
	result := make(map[string]articleCategoryResponse)
	if len(articles) == 0 {
		return result, nil
	}
	ids := make([]pgtype.UUID, 0, len(articles))
	seen := make(map[string]struct{}, len(articles))
	for _, article := range articles {
		if !article.CategoryID.Valid {
			continue
		}
		key := article.CategoryID.String()
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		ids = append(ids, article.CategoryID)
	}
	if len(ids) == 0 {
		return result, nil
	}
	categories, err := queries.GetCategoriesByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, category := range categories {
		resp, err := toArticleCategoryResponse(category)
		if err != nil {
			return nil, err
		}
		result[category.ID.String()] = resp
	}
	return result, nil
}

func articleToRequest(article db.Article, category db.Category) (articleRequest, error) {
	request := articleRequest{
		Type:             "",
		SchemaVersion:    article.SchemaVersion,
		Slug:             article.Slug,
		Category:         category.Slug,
		EstimatedMinutes: article.EstimatedMinutes,
		Tags:             article.Tags,
		Difficulty:       article.Difficulty,
		ShowProgress:     boolPointer(article.ShowProgress),
		AllowInteraction: boolPointer(article.AllowInteraction),
		Status:           article.Status,
		IsFeatured:       article.IsFeatured,
		SortOrder:        article.SortOrder,
		Access:           article.Access,
	}
	if article.Kind == "academy" {
		request.Type = "academy_article"
	}
	if err := json.Unmarshal(article.Title, &request.Title); err != nil {
		return articleRequest{}, err
	}
	if err := json.Unmarshal(article.Summary, &request.Summary); err != nil {
		return articleRequest{}, err
	}
	if len(article.Excerpt) > 0 {
		if err := json.Unmarshal(article.Excerpt, &request.Excerpt); err != nil {
			return articleRequest{}, err
		}
	}
	if len(article.Description) > 0 {
		if err := json.Unmarshal(article.Description, &request.Description); err != nil {
			return articleRequest{}, err
		}
	}
	if article.CoverUrl.Valid {
		request.CoverURL = &article.CoverUrl.String
	}
	if article.YoutubeID.Valid {
		request.YoutubeID = &article.YoutubeID.String
	}
	if article.PlatformID.Valid {
		value := article.PlatformID.String()
		request.PlatformID = &value
	}
	if article.PublishedAt.Valid {
		value := article.PublishedAt.Time
		request.PublishedAt = &value
	}
	if len(article.BodyMd) > 0 {
		if err := json.Unmarshal(article.BodyMd, &request.BodyMD); err != nil {
			return articleRequest{}, err
		}
	}
	if len(article.Blocks) > 0 {
		request.Blocks = article.Blocks
	}
	return request, nil
}

func toArticleResponse(article db.Article, category articleCategoryResponse) articleResponse {
	response := articleResponse{
		ID:         article.ID.String(),
		Kind:       article.Kind,
		Slug:       article.Slug,
		Category:   category,
		Status:     article.Status,
		IsFeatured: article.IsFeatured,
		SortOrder:  article.SortOrder,
		Access:     article.Access,
	}

	if article.Kind == "academy" {
		response.Type = "academy_article"
		response.SchemaVersion = article.SchemaVersion
		response.EstimatedMinutes = &article.EstimatedMinutes
		response.Tags = article.Tags
		if response.Tags == nil {
			response.Tags = []string{}
		}
		response.Difficulty = &article.Difficulty
		response.ShowProgress = &article.ShowProgress
		response.AllowInteraction = &article.AllowInteraction
		blocks := []map[string]any{}
		if len(article.Blocks) > 0 {
			_ = json.Unmarshal(article.Blocks, &blocks)
		}
		response.Blocks = &blocks
	}
	_ = json.Unmarshal(article.Title, &response.Title)
	_ = json.Unmarshal(article.Summary, &response.Summary)
	if len(article.Excerpt) > 0 {
		_ = json.Unmarshal(article.Excerpt, &response.Excerpt)
	}
	if len(article.Description) > 0 {
		_ = json.Unmarshal(article.Description, &response.Description)
	}
	if article.CoverUrl.Valid {
		response.CoverURL = &article.CoverUrl.String
	}
	if article.YoutubeID.Valid {
		response.YoutubeID = &article.YoutubeID.String
	}
	if len(article.BodyMd) > 0 {
		_ = json.Unmarshal(article.BodyMd, &response.BodyMD)
	}
	if article.PlatformID.Valid {
		value := article.PlatformID.String()
		response.PlatformID = &value
	}
	if article.PublishedAt.Valid {
		value := article.PublishedAt.Time.UTC().Format(time.RFC3339)
		response.PublishedAt = &value
	}
	if article.AuthorID.Valid {
		value := article.AuthorID.String()
		response.AuthorID = &value
	}
	if article.CreatedAt.Valid {
		response.CreatedAt = article.CreatedAt.Time.UTC().Format(time.RFC3339)
	}
	if article.UpdatedAt.Valid {
		response.UpdatedAt = article.UpdatedAt.Time.UTC().Format(time.RFC3339)
	}
	return response
}

func boolPointer(value bool) *bool {
	return &value
}

func toPublicArticleResponse(article db.Article, category articleCategoryResponse, isPlus bool) articleResponse {
	response := toArticleResponse(article, category)
	if article.Kind != "academy" || article.Access != "plus" || isPlus {
		return response
	}

	response.BodyMD = nil
	if response.Blocks != nil {
		previewBlocks := make([]map[string]any, 0, len(*response.Blocks))
		for _, block := range *response.Blocks {
			if isAcademyPreviewBlock(block) {
				previewBlocks = append(previewBlocks, block)
			}
		}
		response.Blocks = &previewBlocks
	}
	response.ContentTruncated = true
	return response
}

func isAcademyPreviewBlock(block map[string]any) bool {
	preview, ok := block["preview"].(bool)
	return ok && preview
}
