-- name: ListPlatforms :many
SELECT id, slug, name, logo_url, website_url, referral_url, tagline, description,
       work_types, available_in_id, status, is_featured, sort_order, created_at, updated_at
FROM platforms
ORDER BY sort_order ASC, name ASC;

-- name: ListActivePlatforms :many
SELECT id, slug, name, logo_url, website_url, referral_url, tagline, description,
       work_types, available_in_id, status, is_featured, sort_order, created_at, updated_at
FROM platforms
WHERE status = 'active'
ORDER BY is_featured DESC, sort_order ASC, name ASC;

-- name: GetPlatformBySlug :one
SELECT id, slug, name, logo_url, website_url, referral_url, tagline, description,
       work_types, available_in_id, status, is_featured, sort_order, created_at, updated_at
FROM platforms
WHERE slug = $1;

-- name: GetActivePlatformBySlug :one
SELECT id, slug, name, logo_url, website_url, referral_url, tagline, description,
       work_types, available_in_id, status, is_featured, sort_order, created_at, updated_at
FROM platforms
WHERE slug = $1 AND status = 'active';

-- name: CreatePlatform :one
INSERT INTO platforms (
  slug, name, logo_url, website_url, referral_url, tagline, description,
  work_types, available_in_id, status, is_featured, sort_order
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12
)
RETURNING id, slug, name, logo_url, website_url, referral_url, tagline, description,
          work_types, available_in_id, status, is_featured, sort_order, created_at, updated_at;

-- name: UpdatePlatform :one
UPDATE platforms
SET slug = $2,
    name = $3,
    logo_url = $4,
    website_url = $5,
    referral_url = $6,
    tagline = $7,
    description = $8,
    work_types = $9,
    available_in_id = $10,
    status = $11,
    is_featured = $12,
    sort_order = $13,
    updated_at = NOW()
WHERE slug = $1
RETURNING id, slug, name, logo_url, website_url, referral_url, tagline, description,
          work_types, available_in_id, status, is_featured, sort_order, created_at, updated_at;

-- name: DeletePlatform :exec
DELETE FROM platforms
WHERE slug = $1;
