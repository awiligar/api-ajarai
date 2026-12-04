-- name: ListTags :many
SELECT id, slug, name, created_at, updated_at
FROM tags
ORDER BY slug ASC;

-- name: ListPublicTags :many
SELECT tags.id, tags.slug, tags.name, tags.created_at, tags.updated_at
FROM tags
WHERE EXISTS (
  SELECT 1
  FROM job_tags
  JOIN jobs ON jobs.id = job_tags.job_id
  JOIN platforms ON platforms.id = jobs.platform_id
  WHERE job_tags.tag_id = tags.id
    AND jobs.status IN ('active', 'closed')
    AND (jobs.status = 'closed' OR jobs.expires_at IS NULL OR jobs.expires_at > NOW())
    AND platforms.status = 'active'
)
ORDER BY tags.slug ASC;

-- name: GetTagsBySlugs :many
SELECT slug
FROM tags
WHERE slug = ANY(sqlc.arg(slugs)::text[])
ORDER BY slug ASC;

-- name: CreateTag :one
INSERT INTO tags (slug, name)
VALUES ($1, $2)
RETURNING id, slug, name, created_at, updated_at;

-- name: ListJobTagsByJobID :many
SELECT tags.slug, tags.name
FROM job_tags
JOIN tags ON tags.id = job_tags.tag_id
WHERE job_tags.job_id = $1
ORDER BY tags.slug ASC;

-- name: ListJobTagsByJobIDs :many
SELECT job_tags.job_id, tags.slug, tags.name
FROM job_tags
JOIN tags ON tags.id = job_tags.tag_id
WHERE job_tags.job_id = ANY(sqlc.arg(job_ids)::uuid[])
ORDER BY job_tags.job_id, tags.slug;

-- name: DeleteJobTagsNotIn :exec
DELETE FROM job_tags
WHERE job_id = sqlc.arg(job_id)
  AND NOT EXISTS (
    SELECT 1
    FROM tags
    WHERE tags.id = job_tags.tag_id
      AND tags.slug = ANY(sqlc.arg(tag_slugs)::text[])
  );

-- name: CreateJobTags :exec
INSERT INTO job_tags (job_id, tag_id)
SELECT sqlc.arg(job_id), tags.id
FROM tags
WHERE tags.slug = ANY(sqlc.arg(tag_slugs)::text[])
ON CONFLICT DO NOTHING;
