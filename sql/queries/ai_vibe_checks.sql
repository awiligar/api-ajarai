-- name: ListAIVibeChecks :many
SELECT id, slug, title, prompt, response_a, response_b, model_a, model_b, pseudonym_a, pseudonym_b, image_url, status, published_at, created_at, updated_at
FROM ai_vibe_checks
ORDER BY created_at DESC, id;

-- name: GetAIVibeCheck :one
SELECT id, slug, title, prompt, response_a, response_b, model_a, model_b, pseudonym_a, pseudonym_b, image_url, status, published_at, created_at, updated_at
FROM ai_vibe_checks
WHERE id = $1;

-- name: GetAIVibeCheckForUpdate :one
SELECT id, slug, title, prompt, response_a, response_b, model_a, model_b, pseudonym_a, pseudonym_b, image_url, status, published_at, created_at, updated_at
FROM ai_vibe_checks
WHERE id = $1
FOR UPDATE;

-- name: GetPublicAIVibeCheck :one
SELECT id, slug, title, prompt, response_a, response_b, pseudonym_a, pseudonym_b, image_url
FROM ai_vibe_checks
WHERE id = $1
  AND status = 'published'
  AND published_at <= NOW();

-- name: ListAIVibeChecksForSelection :many
SELECT c.id, count(v.id)::BIGINT AS vote_count
FROM ai_vibe_checks c
LEFT JOIN ai_vibe_check_votes v
  ON v.check_id = c.id
  AND v.locale = $1
WHERE c.status = 'published'
  AND c.published_at <= NOW()
GROUP BY c.id
ORDER BY c.id;

-- name: CreateAIVibeCheck :one
INSERT INTO ai_vibe_checks (slug, title, prompt, response_a, response_b, model_a, model_b, pseudonym_a, pseudonym_b, image_url)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING id, slug, title, prompt, response_a, response_b, model_a, model_b, pseudonym_a, pseudonym_b, image_url, status, published_at, created_at, updated_at;

-- name: UpdateAIVibeCheck :one
UPDATE ai_vibe_checks
SET prompt = $2,
    response_a = $3,
    response_b = $4,
    model_a = $5,
    model_b = $6,
    pseudonym_a = $7,
    pseudonym_b = $8,
    image_url = $9,
    slug = $10,
    title = $11,
    updated_at = NOW()
WHERE id = $1 AND status = 'draft'
RETURNING id, slug, title, prompt, response_a, response_b, model_a, model_b, pseudonym_a, pseudonym_b, image_url, status, published_at, created_at, updated_at;

-- name: PublishAIVibeCheck :one
UPDATE ai_vibe_checks
SET status = 'published',
    published_at = NOW(),
    updated_at = NOW()
WHERE id = $1 AND status = 'draft'
RETURNING id, slug, title, prompt, response_a, response_b, model_a, model_b, pseudonym_a, pseudonym_b, image_url, status, published_at, created_at, updated_at;

-- name: HideAIVibeCheck :execrows
UPDATE ai_vibe_checks
SET status = 'hidden',
    updated_at = NOW()
WHERE id = $1 AND status <> 'hidden';

-- name: GetAIVibeCheckResults :one
SELECT
  count(*)::BIGINT AS total_votes,
  count(*) FILTER (WHERE choice = 'a_much_more_human')::BIGINT AS votes_a_much_more_human,
  count(*) FILTER (WHERE choice = 'a_more_human')::BIGINT AS votes_a_more_human,
  count(*) FILTER (WHERE choice = 'a_slightly_more_human')::BIGINT AS votes_a_slightly_more_human,
  count(*) FILTER (WHERE choice = 'no_difference')::BIGINT AS votes_no_difference,
  count(*) FILTER (WHERE choice = 'b_slightly_more_human')::BIGINT AS votes_b_slightly_more_human,
  count(*) FILTER (WHERE choice = 'b_more_human')::BIGINT AS votes_b_more_human,
  count(*) FILTER (WHERE choice = 'b_much_more_human')::BIGINT AS votes_b_much_more_human,
  count(*) FILTER (WHERE 'does_not_sound_human' = ANY(flags_a))::BIGINT AS a_does_not_sound_human,
  count(*) FILTER (WHERE 'sounds_like_a_template' = ANY(flags_a))::BIGINT AS a_sounds_like_a_template,
  count(*) FILTER (WHERE 'vague_or_generic' = ANY(flags_a))::BIGINT AS a_vague_or_generic,
  count(*) FILTER (WHERE 'too_perfect' = ANY(flags_a))::BIGINT AS a_too_perfect,
  count(*) FILTER (WHERE 'does_not_sound_human' = ANY(flags_b))::BIGINT AS b_does_not_sound_human,
  count(*) FILTER (WHERE 'sounds_like_a_template' = ANY(flags_b))::BIGINT AS b_sounds_like_a_template,
  count(*) FILTER (WHERE 'vague_or_generic' = ANY(flags_b))::BIGINT AS b_vague_or_generic,
  count(*) FILTER (WHERE 'too_perfect' = ANY(flags_b))::BIGINT AS b_too_perfect
FROM ai_vibe_check_votes
WHERE check_id = $1 AND locale = $2;

-- name: UpsertAIVibeCheckVote :exec
INSERT INTO ai_vibe_check_votes (check_id, locale, voter_hash, choice, flags_a, flags_b)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (check_id, locale, voter_hash) DO UPDATE
SET choice = EXCLUDED.choice,
    flags_a = EXCLUDED.flags_a,
    flags_b = EXCLUDED.flags_b,
    updated_at = NOW();
