-- name: ListPublicJobs :many
SELECT id, platform_id, slug, title, about, requirements, work_type,
       pay_min, pay_max, pay_currency, pay_unit, apply_url,
       status, expires_at, created_at, updated_at
FROM jobs
WHERE status IN ('active', 'closed')
  AND (status = 'closed' OR expires_at IS NULL OR expires_at > NOW())
  AND (
    sqlc.narg(tag_slug)::text IS NULL
    OR EXISTS (
      SELECT 1
      FROM job_tags
      JOIN tags ON tags.id = job_tags.tag_id
      WHERE job_tags.job_id = jobs.id
        AND tags.slug = sqlc.narg(tag_slug)::text
    )
  )
  AND EXISTS (
    SELECT 1
    FROM platforms
    WHERE platforms.id = jobs.platform_id
      AND platforms.status = 'active'
  )
ORDER BY CASE WHEN status = 'closed' THEN 1 ELSE 0 END, created_at DESC, slug ASC;

-- name: GetPublicJobBySlug :one
SELECT id, platform_id, slug, title, about, requirements, work_type,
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
SELECT id, platform_id, slug, title, about, requirements, work_type,
       pay_min, pay_max, pay_currency, pay_unit, apply_url,
       status, expires_at, created_at, updated_at
FROM jobs
ORDER BY created_at DESC, slug ASC;

-- name: GetJobBySlug :one
SELECT id, platform_id, slug, title, about, requirements, work_type,
       pay_min, pay_max, pay_currency, pay_unit, apply_url,
       status, expires_at, created_at, updated_at
FROM jobs
WHERE slug = $1;

-- name: GetJobForUpdate :one
SELECT id, platform_id, slug, title, about, requirements, work_type,
       pay_min, pay_max, pay_currency, pay_unit, apply_url,
       status, expires_at, created_at, updated_at
FROM jobs
WHERE slug = $1
FOR UPDATE;

-- name: CreateJob :one
INSERT INTO jobs (
  platform_id, slug, title, about, requirements, work_type,
  pay_min, pay_max, pay_currency, pay_unit, apply_url,
  status, expires_at
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13
)
RETURNING id, platform_id, slug, title, about, requirements, work_type,
          pay_min, pay_max, pay_currency, pay_unit, apply_url,
          status, expires_at, created_at, updated_at;

-- name: UpdateJob :one
UPDATE jobs
SET platform_id = $2,
    slug = $3,
    title = $4,
    about = $5,
    requirements = $6,
    work_type = $7,
    pay_min = $8,
    pay_max = $9,
    pay_currency = $10,
    pay_unit = $11,
    apply_url = $12,
    status = $13,
    expires_at = $14,
    updated_at = NOW()
WHERE slug = $1
RETURNING id, platform_id, slug, title, about, requirements, work_type,
          pay_min, pay_max, pay_currency, pay_unit, apply_url,
          status, expires_at, created_at, updated_at;

-- name: DeleteJob :exec
DELETE FROM jobs
WHERE slug = $1;
