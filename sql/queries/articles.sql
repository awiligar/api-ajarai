-- name: ListPublicArticles :many
SELECT id, kind, slug, schema_version, title, summary, description, cover_url, youtube_id, body_md, blocks,
       estimated_minutes, tags, difficulty, show_progress, allow_interaction, excerpt,
       platform_id, status, is_featured, sort_order, published_at, author_id, access,
       created_at, updated_at
FROM articles
WHERE kind = $1
  AND status = 'published'
  AND (published_at IS NULL OR published_at <= NOW())
ORDER BY is_featured DESC, sort_order ASC, COALESCE(published_at, created_at) DESC, slug ASC;

-- name: GetPublicArticleByKindAndSlug :one
SELECT id, kind, slug, schema_version, title, summary, description, cover_url, youtube_id, body_md, blocks,
       estimated_minutes, tags, difficulty, show_progress, allow_interaction, excerpt,
       platform_id, status, is_featured, sort_order, published_at, author_id, access,
       created_at, updated_at
FROM articles
WHERE kind = $1
  AND slug = $2
  AND status = 'published'
  AND (published_at IS NULL OR published_at <= NOW());

-- name: ListArticles :many
SELECT id, kind, slug, schema_version, title, summary, description, cover_url, youtube_id, body_md, blocks,
       estimated_minutes, tags, difficulty, show_progress, allow_interaction, excerpt,
       platform_id, status, is_featured, sort_order, published_at, author_id, access,
       created_at, updated_at
FROM articles
WHERE ($1 = '' OR kind = $1)
ORDER BY sort_order ASC, created_at DESC, kind ASC, slug ASC;

-- name: GetArticleByKindAndSlug :one
SELECT id, kind, slug, schema_version, title, summary, description, cover_url, youtube_id, body_md, blocks,
       estimated_minutes, tags, difficulty, show_progress, allow_interaction, excerpt,
       platform_id, status, is_featured, sort_order, published_at, author_id, access,
       created_at, updated_at
FROM articles
WHERE kind = $1 AND slug = $2;

-- name: GetArticleForUpdate :one
SELECT id, kind, slug, schema_version, title, summary, description, cover_url, youtube_id, body_md, blocks,
       estimated_minutes, tags, difficulty, show_progress, allow_interaction, excerpt,
       platform_id, status, is_featured, sort_order, published_at, author_id, access,
       created_at, updated_at
FROM articles
WHERE kind = $1 AND slug = $2
FOR UPDATE;

-- name: CreateArticle :one
INSERT INTO articles (
  kind, slug, schema_version, title, summary, description, cover_url, youtube_id, body_md, blocks,
  estimated_minutes, tags, difficulty, show_progress, allow_interaction, excerpt,
  platform_id, status, is_featured, sort_order, published_at, author_id, access
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16,
  $17, $18, $19, $20, $21, $22, $23
)
RETURNING id, kind, slug, schema_version, title, summary, description, cover_url, youtube_id, body_md, blocks,
          estimated_minutes, tags, difficulty, show_progress, allow_interaction, excerpt,
          platform_id, status, is_featured, sort_order, published_at, author_id, access,
          created_at, updated_at;

-- name: UpdateArticle :one
UPDATE articles
SET slug = $3,
    schema_version = $4,
    title = $5,
    summary = $6,
    description = $7,
    cover_url = $8,
    youtube_id = $9,
    body_md = $10,
    blocks = $11,
    estimated_minutes = $12,
    tags = $13,
    difficulty = $14,
    show_progress = $15,
    allow_interaction = $16,
    excerpt = $17,
    platform_id = $18,
    status = $19,
    is_featured = $20,
    sort_order = $21,
    published_at = $22,
    access = $23,
    updated_at = NOW()
WHERE kind = $1 AND slug = $2
RETURNING id, kind, slug, schema_version, title, summary, description, cover_url, youtube_id, body_md, blocks,
          estimated_minutes, tags, difficulty, show_progress, allow_interaction, excerpt,
          platform_id, status, is_featured, sort_order, published_at, author_id, access,
          created_at, updated_at;

-- name: HideArticle :execrows
UPDATE articles
SET status = 'hidden',
    updated_at = NOW()
WHERE kind = $1 AND slug = $2;
