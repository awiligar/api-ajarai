-- name: ListPublicArticles :many
SELECT id, kind, slug, title, summary, cover_url, youtube_id, body_md, blocks,
       platform_id, status, is_featured, published_at, author_id, access,
       created_at, updated_at
FROM articles
WHERE kind = $1
  AND status = 'published'
  AND (published_at IS NULL OR published_at <= NOW())
ORDER BY is_featured DESC, COALESCE(published_at, created_at) DESC, slug ASC;

-- name: GetPublicArticleByKindAndSlug :one
SELECT id, kind, slug, title, summary, cover_url, youtube_id, body_md, blocks,
       platform_id, status, is_featured, published_at, author_id, access,
       created_at, updated_at
FROM articles
WHERE kind = $1
  AND slug = $2
  AND status = 'published'
  AND (published_at IS NULL OR published_at <= NOW());

-- name: ListArticles :many
SELECT id, kind, slug, title, summary, cover_url, youtube_id, body_md, blocks,
       platform_id, status, is_featured, published_at, author_id, access,
       created_at, updated_at
FROM articles
WHERE ($1 = '' OR kind = $1)
ORDER BY created_at DESC, kind ASC, slug ASC;

-- name: GetArticleByKindAndSlug :one
SELECT id, kind, slug, title, summary, cover_url, youtube_id, body_md, blocks,
       platform_id, status, is_featured, published_at, author_id, access,
       created_at, updated_at
FROM articles
WHERE kind = $1 AND slug = $2;

-- name: GetArticleForUpdate :one
SELECT id, kind, slug, title, summary, cover_url, youtube_id, body_md, blocks,
       platform_id, status, is_featured, published_at, author_id, access,
       created_at, updated_at
FROM articles
WHERE kind = $1 AND slug = $2
FOR UPDATE;

-- name: CreateArticle :one
INSERT INTO articles (
  kind, slug, title, summary, cover_url, youtube_id, body_md, blocks,
  platform_id, status, is_featured, published_at, author_id, access
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14
)
RETURNING id, kind, slug, title, summary, cover_url, youtube_id, body_md, blocks,
          platform_id, status, is_featured, published_at, author_id, access,
          created_at, updated_at;

-- name: UpdateArticle :one
UPDATE articles
SET slug = $3,
    title = $4,
    summary = $5,
    cover_url = $6,
    youtube_id = $7,
    body_md = $8,
    blocks = $9,
    platform_id = $10,
    status = $11,
    is_featured = $12,
    published_at = $13,
    access = $14,
    updated_at = NOW()
WHERE kind = $1 AND slug = $2
RETURNING id, kind, slug, title, summary, cover_url, youtube_id, body_md, blocks,
          platform_id, status, is_featured, published_at, author_id, access,
          created_at, updated_at;

-- name: HideArticle :execrows
UPDATE articles
SET status = 'hidden',
    updated_at = NOW()
WHERE kind = $1 AND slug = $2;
