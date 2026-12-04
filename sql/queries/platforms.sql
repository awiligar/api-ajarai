-- name: ListPlatforms :many
SELECT id, slug, name, alternate_name, parent_company, business_model, logo_url,
       website_url, referral_url, tagline, overview,
       rating_source, rating_score, rating_review_count, rating_url, rating_as_of,
       typical_pay_amount, typical_pay_currency, typical_pay_unit,
       typical_pay_sample_size, typical_pay_as_of,
       status, is_featured, sort_order, created_at, updated_at
FROM platforms
ORDER BY sort_order ASC, name ASC;

-- name: ListActivePlatforms :many
SELECT id, slug, name, alternate_name, parent_company, business_model, logo_url,
       website_url, referral_url, tagline, overview,
       rating_source, rating_score, rating_review_count, rating_url, rating_as_of,
       typical_pay_amount, typical_pay_currency, typical_pay_unit,
       typical_pay_sample_size, typical_pay_as_of,
       status, is_featured, sort_order, created_at, updated_at
FROM platforms
WHERE status = 'active'
ORDER BY is_featured DESC, sort_order ASC, name ASC;

-- name: GetPlatformBySlug :one
SELECT id, slug, name, alternate_name, parent_company, business_model, logo_url,
       website_url, referral_url, tagline, overview,
       rating_source, rating_score, rating_review_count, rating_url, rating_as_of,
       typical_pay_amount, typical_pay_currency, typical_pay_unit,
       typical_pay_sample_size, typical_pay_as_of,
       status, is_featured, sort_order, created_at, updated_at
FROM platforms
WHERE slug = $1;

-- name: GetPlatformForUpdate :one
SELECT id, slug, name, alternate_name, parent_company, business_model, logo_url,
       website_url, referral_url, tagline, overview,
       rating_source, rating_score, rating_review_count, rating_url, rating_as_of,
       typical_pay_amount, typical_pay_currency, typical_pay_unit,
       typical_pay_sample_size, typical_pay_as_of,
       status, is_featured, sort_order, created_at, updated_at
FROM platforms
WHERE slug = $1
FOR UPDATE;

-- name: GetActivePlatformBySlug :one
SELECT id, slug, name, alternate_name, parent_company, business_model, logo_url,
       website_url, referral_url, tagline, overview,
       rating_source, rating_score, rating_review_count, rating_url, rating_as_of,
       typical_pay_amount, typical_pay_currency, typical_pay_unit,
       typical_pay_sample_size, typical_pay_as_of,
       status, is_featured, sort_order, created_at, updated_at
FROM platforms
WHERE slug = $1 AND status = 'active';

-- name: CreatePlatform :one
INSERT INTO platforms (
  slug, name, alternate_name, parent_company, business_model, logo_url, website_url,
  referral_url, tagline, overview,
  rating_source, rating_score, rating_review_count, rating_url, rating_as_of,
  typical_pay_amount, typical_pay_currency, typical_pay_unit,
  typical_pay_sample_size, typical_pay_as_of,
  status, is_featured, sort_order
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10,
  $11, $12, $13, $14, $15,
  $16, $17, $18, $19, $20,
  $21, $22, $23
)
RETURNING id, slug, name, alternate_name, parent_company, business_model, logo_url,
          website_url, referral_url, tagline, overview,
          rating_source, rating_score, rating_review_count, rating_url, rating_as_of,
          typical_pay_amount, typical_pay_currency, typical_pay_unit,
          typical_pay_sample_size, typical_pay_as_of,
          status, is_featured, sort_order, created_at, updated_at;

-- name: UpdatePlatform :one
UPDATE platforms
SET slug = $2,
    name = $3,
    alternate_name = $4,
    parent_company = $5,
    business_model = $6,
    logo_url = $7,
    website_url = $8,
    referral_url = $9,
    tagline = $10,
    overview = $11,
    rating_source = $12,
    rating_score = $13,
    rating_review_count = $14,
    rating_url = $15,
    rating_as_of = $16,
    typical_pay_amount = $17,
    typical_pay_currency = $18,
    typical_pay_unit = $19,
    typical_pay_sample_size = $20,
    typical_pay_as_of = $21,
    status = $22,
    is_featured = $23,
    sort_order = $24,
    updated_at = NOW()
WHERE slug = $1
RETURNING id, slug, name, alternate_name, parent_company, business_model, logo_url,
          website_url, referral_url, tagline, overview,
          rating_source, rating_score, rating_review_count, rating_url, rating_as_of,
          typical_pay_amount, typical_pay_currency, typical_pay_unit,
          typical_pay_sample_size, typical_pay_as_of,
          status, is_featured, sort_order, created_at, updated_at;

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
