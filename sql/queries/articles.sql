-- name: ListPublicArticles :many
SELECT articles.id, articles.kind, articles.slug, articles.schema_version, articles.title, articles.summary,
       articles.description, articles.cover_url, articles.youtube_id, articles.body_md, articles.blocks,
       articles.estimated_minutes, articles.tags, articles.difficulty, articles.show_progress,
       articles.allow_interaction, articles.excerpt, articles.platform_id, articles.category_id,
       articles.status, articles.is_featured, articles.sort_order, articles.published_at,
       articles.author_id, articles.access, articles.created_at, articles.updated_at
FROM articles
JOIN categories ON categories.id = articles.category_id
WHERE articles.kind = sqlc.arg(kind)::text
  AND (sqlc.arg(category_slug)::text = '' OR categories.slug = sqlc.arg(category_slug)::text)
  AND articles.status = 'published'
  AND (articles.published_at IS NULL OR articles.published_at <= NOW())
ORDER BY articles.is_featured DESC, articles.sort_order ASC, COALESCE(articles.published_at, articles.created_at) DESC, articles.slug ASC;

-- name: GetPublicArticleByKindAndSlug :one
SELECT id, kind, slug, schema_version, title, summary, description, cover_url, youtube_id, body_md, blocks,
       estimated_minutes, tags, difficulty, show_progress, allow_interaction, excerpt,
       platform_id, category_id, status, is_featured, sort_order, published_at, author_id, access,
       created_at, updated_at
FROM articles
WHERE kind = $1
  AND slug = $2
  AND status = 'published'
  AND (published_at IS NULL OR published_at <= NOW());

-- name: ListArticles :many
SELECT articles.id, articles.kind, articles.slug, articles.schema_version, articles.title, articles.summary,
       articles.description, articles.cover_url, articles.youtube_id, articles.body_md, articles.blocks,
       articles.estimated_minutes, articles.tags, articles.difficulty, articles.show_progress,
       articles.allow_interaction, articles.excerpt, articles.platform_id, articles.category_id,
       articles.status, articles.is_featured, articles.sort_order, articles.published_at,
       articles.author_id, articles.access, articles.created_at, articles.updated_at
FROM articles
JOIN categories ON categories.id = articles.category_id
WHERE (sqlc.arg(kind)::text = '' OR articles.kind = sqlc.arg(kind)::text)
  AND (sqlc.arg(category_slug)::text = '' OR categories.slug = sqlc.arg(category_slug)::text)
ORDER BY articles.sort_order ASC, articles.created_at DESC, articles.kind ASC, articles.slug ASC;

-- name: GetArticleByKindAndSlug :one
SELECT id, kind, slug, schema_version, title, summary, description, cover_url, youtube_id, body_md, blocks,
       estimated_minutes, tags, difficulty, show_progress, allow_interaction, excerpt,
       platform_id, category_id, status, is_featured, sort_order, published_at, author_id, access,
       created_at, updated_at
FROM articles
WHERE kind = $1 AND slug = $2;

-- name: GetArticleForUpdate :one
SELECT id, kind, slug, schema_version, title, summary, description, cover_url, youtube_id, body_md, blocks,
       estimated_minutes, tags, difficulty, show_progress, allow_interaction, excerpt,
       platform_id, category_id, status, is_featured, sort_order, published_at, author_id, access,
       created_at, updated_at
FROM articles
WHERE kind = $1 AND slug = $2
FOR UPDATE;

-- name: CreateArticle :one
INSERT INTO articles (
  kind, slug, schema_version, title, summary, description, cover_url, youtube_id, body_md, blocks,
  estimated_minutes, tags, difficulty, show_progress, allow_interaction, excerpt,
  platform_id, category_id, status, is_featured, sort_order, published_at, author_id, access
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16,
  $17, $18, $19, $20, $21, $22, $23, $24
)
RETURNING id, kind, slug, schema_version, title, summary, description, cover_url, youtube_id, body_md, blocks,
          estimated_minutes, tags, difficulty, show_progress, allow_interaction, excerpt,
          platform_id, category_id, status, is_featured, sort_order, published_at, author_id, access,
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
    category_id = $19,
    status = $20,
    is_featured = $21,
    sort_order = $22,
    published_at = $23,
    access = $24,
    updated_at = NOW()
WHERE kind = $1 AND slug = $2
RETURNING id, kind, slug, schema_version, title, summary, description, cover_url, youtube_id, body_md, blocks,
          estimated_minutes, tags, difficulty, show_progress, allow_interaction, excerpt,
          platform_id, category_id, status, is_featured, sort_order, published_at, author_id, access,
          created_at, updated_at;

-- name: HideArticle :execrows
UPDATE articles
SET status = 'hidden',
    updated_at = NOW()
WHERE kind = $1 AND slug = $2;
