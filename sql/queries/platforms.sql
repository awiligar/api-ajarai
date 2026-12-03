-- name: ListPlatforms :many
SELECT id, slug, name, logo_url, website_url, referral_url, tagline, description,
       available_in_id, status, is_featured, sort_order, created_at, updated_at
FROM platforms
ORDER BY sort_order ASC, name ASC;

-- name: ListActivePlatforms :many
SELECT id, slug, name, logo_url, website_url, referral_url, tagline, description,
       available_in_id, status, is_featured, sort_order, created_at, updated_at
FROM platforms
WHERE status = 'active'
ORDER BY is_featured DESC, sort_order ASC, name ASC;

-- name: GetPlatformBySlug :one
SELECT id, slug, name, logo_url, website_url, referral_url, tagline, description,
       available_in_id, status, is_featured, sort_order, created_at, updated_at
FROM platforms
WHERE slug = $1;

-- name: GetPlatformForUpdate :one
SELECT id, slug, name, logo_url, website_url, referral_url, tagline, description,
       available_in_id, status, is_featured, sort_order, created_at, updated_at
FROM platforms
WHERE slug = $1
FOR UPDATE;

-- name: GetActivePlatformBySlug :one
SELECT id, slug, name, logo_url, website_url, referral_url, tagline, description,
       available_in_id, status, is_featured, sort_order, created_at, updated_at
FROM platforms
WHERE slug = $1 AND status = 'active';

-- name: CreatePlatform :one
INSERT INTO platforms (
  slug, name, logo_url, website_url, referral_url, tagline, description,
  available_in_id, status, is_featured, sort_order
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
)
RETURNING id, slug, name, logo_url, website_url, referral_url, tagline, description,
          available_in_id, status, is_featured, sort_order, created_at, updated_at;

-- name: UpdatePlatform :one
UPDATE platforms
SET slug = $2,
    name = $3,
    logo_url = $4,
    website_url = $5,
    referral_url = $6,
    tagline = $7,
    description = $8,
    available_in_id = $9,
    status = $10,
    is_featured = $11,
    sort_order = $12,
    updated_at = NOW()
WHERE slug = $1
RETURNING id, slug, name, logo_url, website_url, referral_url, tagline, description,
          available_in_id, status, is_featured, sort_order, created_at, updated_at;

-- name: HidePlatform :execrows
UPDATE platforms
SET status = 'hidden',
    updated_at = NOW()
WHERE slug = $1;

-- name: ListPlatformWorkTypesByPlatformIDs :many
SELECT platform_work_types.platform_id, platform_work_types.work_type_code
FROM platform_work_types
JOIN work_types ON work_types.code = platform_work_types.work_type_code
WHERE platform_work_types.platform_id = ANY(sqlc.arg(platform_ids)::uuid[])
ORDER BY platform_work_types.platform_id, work_types.sort_order, platform_work_types.work_type_code;

-- name: ListPlatformWorkTypesByPlatformID :many
SELECT platform_work_types.work_type_code
FROM platform_work_types
JOIN work_types ON work_types.code = platform_work_types.work_type_code
WHERE platform_work_types.platform_id = $1
ORDER BY work_types.sort_order, platform_work_types.work_type_code;

-- name: DeletePlatformWorkTypesNotIn :exec
DELETE FROM platform_work_types
WHERE platform_id = sqlc.arg(platform_id)
  AND NOT (work_type_code = ANY(sqlc.arg(work_type_codes)::text[]));

-- name: CreatePlatformWorkTypes :exec
INSERT INTO platform_work_types (platform_id, work_type_code)
SELECT sqlc.arg(platform_id), unnest(sqlc.arg(work_type_codes)::text[])
ON CONFLICT DO NOTHING;
