-- name: GetAcademyProgress :one
SELECT state, updated_at
FROM academy_progress
WHERE user_id = $1 AND article_id = $2;

-- name: UpsertAcademyProgress :one
INSERT INTO academy_progress (user_id, article_id, state)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, article_id) DO UPDATE
SET state = EXCLUDED.state,
    updated_at = NOW()
RETURNING state, updated_at;
