-- name: CreateMagicLink :one
INSERT INTO magic_links (email, token_hash, expires_at)
VALUES ($1, $2, $3)
RETURNING id, email, expires_at, created_at;

-- name: CountRecentMagicLinks :one
SELECT count(*) FROM magic_links
WHERE email = $1 AND created_at > NOW() - INTERVAL '15 minutes';

-- name: ConsumeMagicLink :one
WITH consumed AS (
  UPDATE magic_links
  SET used_at = NOW()
  WHERE token_hash = $1
    AND used_at IS NULL
    AND expires_at > NOW()
  RETURNING email
)
INSERT INTO users (email, last_login_at)
SELECT email, NOW() FROM consumed
ON CONFLICT (email) DO UPDATE SET last_login_at = NOW()
RETURNING id AS user_id;

-- name: CreateSession :one
INSERT INTO sessions (user_id, token_hash, expires_at)
VALUES ($1, $2, $3)
RETURNING id, user_id, expires_at, created_at;

-- name: GetUserBySessionTokenHash :one
SELECT
  users.id,
  users.email,
  users.role,
  EXISTS (
    SELECT 1 FROM memberships m
    WHERE m.user_id = users.id
      AND m.revoked_at IS NULL
      AND m.starts_at <= NOW()
      AND (m.ends_at IS NULL OR m.ends_at > NOW())
  ) AS is_plus
FROM sessions
JOIN users ON users.id = sessions.user_id
WHERE sessions.token_hash = $1
  AND sessions.expires_at > NOW();

-- name: DeleteSessionByTokenHash :exec
DELETE FROM sessions
WHERE token_hash = $1;
