-- name: ListWorkTypes :many
SELECT code, name, description, sort_order, created_at, updated_at
FROM work_types
ORDER BY sort_order, code;

-- name: CreateWorkType :one
INSERT INTO work_types (code, name, description, sort_order)
VALUES ($1, $2, $3, $4)
RETURNING code, name, description, sort_order, created_at, updated_at;

-- name: GetWorkTypesByCodes :many
SELECT code
FROM work_types
WHERE code = ANY(sqlc.arg(codes)::text[]);

-- name: PlatformSupportsWorkType :one
SELECT EXISTS (
  SELECT 1
  FROM platform_work_types
  WHERE platform_id = sqlc.arg(platform_id)
    AND work_type_code = sqlc.arg(work_type_code)
);
