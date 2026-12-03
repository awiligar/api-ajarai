-- name: ListPublicJobs :many
SELECT id, platform_id, slug, title, description, work_type,
       pay_min, pay_max, pay_currency, pay_unit, apply_url,
       status, expires_at, created_at, updated_at
FROM jobs
WHERE status IN ('active', 'closed')
  AND (status = 'closed' OR expires_at IS NULL OR expires_at > NOW())
  AND EXISTS (
    SELECT 1
    FROM platforms
    WHERE platforms.id = jobs.platform_id
      AND platforms.status = 'active'
  )
ORDER BY CASE WHEN status = 'closed' THEN 1 ELSE 0 END, created_at DESC, slug ASC;

-- name: GetPublicJobBySlug :one
SELECT id, platform_id, slug, title, description, work_type,
       pay_min, pay_max, pay_currency, pay_unit, apply_url,
       status, expires_at, created_at, updated_at
FROM jobs
WHERE jobs.slug = $1
  AND status IN ('active', 'closed')
  AND (status = 'closed' OR expires_at IS NULL OR expires_at > NOW())
  AND EXISTS (
    SELECT 1
    FROM platforms
    WHERE platforms.id = jobs.platform_id
      AND platforms.status = 'active'
  );

-- name: ListJobs :many
SELECT id, platform_id, slug, title, description, work_type,
       pay_min, pay_max, pay_currency, pay_unit, apply_url,
       status, expires_at, created_at, updated_at
FROM jobs
ORDER BY created_at DESC, slug ASC;

-- name: GetJobBySlug :one
SELECT id, platform_id, slug, title, description, work_type,
       pay_min, pay_max, pay_currency, pay_unit, apply_url,
       status, expires_at, created_at, updated_at
FROM jobs
WHERE slug = $1;

-- name: GetJobForUpdate :one
SELECT id, platform_id, slug, title, description, work_type,
       pay_min, pay_max, pay_currency, pay_unit, apply_url,
       status, expires_at, created_at, updated_at
FROM jobs
WHERE slug = $1
FOR UPDATE;

-- name: CreateJob :one
INSERT INTO jobs (
  platform_id, slug, title, description, work_type,
  pay_min, pay_max, pay_currency, pay_unit, apply_url,
  status, expires_at
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12
)
RETURNING id, platform_id, slug, title, description, work_type,
          pay_min, pay_max, pay_currency, pay_unit, apply_url,
          status, expires_at, created_at, updated_at;

-- name: UpdateJob :one
UPDATE jobs
SET platform_id = $2,
    slug = $3,
    title = $4,
    description = $5,
    work_type = $6,
    pay_min = $7,
    pay_max = $8,
    pay_currency = $9,
    pay_unit = $10,
    apply_url = $11,
    status = $12,
    expires_at = $13,
    updated_at = NOW()
WHERE slug = $1
RETURNING id, platform_id, slug, title, description, work_type,
          pay_min, pay_max, pay_currency, pay_unit, apply_url,
          status, expires_at, created_at, updated_at;

-- name: DeleteJob :exec
DELETE FROM jobs
WHERE slug = $1;
