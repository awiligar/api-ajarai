-- name: ListCategories :many
SELECT id, slug, name, description, sort_order, created_at, updated_at
FROM categories
ORDER BY sort_order ASC, slug ASC;

-- name: GetCategoryByID :one
SELECT id, slug, name, description, sort_order, created_at, updated_at
FROM categories
WHERE id = $1;

-- name: GetCategoriesByIDs :many
SELECT id, slug, name, description, sort_order, created_at, updated_at
FROM categories
WHERE id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY sort_order ASC, slug ASC;

-- name: GetCategoryBySlug :one
SELECT id, slug, name, description, sort_order, created_at, updated_at
FROM categories
WHERE slug = $1;

-- name: GetCategoryForUpdate :one
SELECT id, slug, name, description, sort_order, created_at, updated_at
FROM categories
WHERE slug = $1
FOR UPDATE;

-- name: CreateCategory :one
INSERT INTO categories (slug, name, description, sort_order)
VALUES ($1, $2, $3, $4)
RETURNING id, slug, name, description, sort_order, created_at, updated_at;

-- name: UpdateCategory :one
UPDATE categories
SET slug = $2,
    name = $3,
    description = $4,
    sort_order = $5,
    updated_at = NOW()
WHERE slug = $1
RETURNING id, slug, name, description, sort_order, created_at, updated_at;

-- name: ReassignArticleCategory :exec
UPDATE articles
SET category_id = sqlc.arg(to_category_id),
    updated_at = NOW()
WHERE category_id = sqlc.arg(from_category_id);

-- name: DeleteCategoryByID :execrows
DELETE FROM categories
WHERE id = $1;
