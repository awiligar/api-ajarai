-- name: ListArticleReviews :many
SELECT r.id, r.user_id, r.rating, r.body, r.status, r.created_at, r.updated_at,
       u.display_name
FROM reviews r
JOIN users u ON u.id = r.user_id
WHERE r.article_id = $1 AND r.status = 'visible'
ORDER BY r.created_at DESC;

-- name: GetArticleReviewSummary :one
SELECT COALESCE(AVG(r.rating)::float8, 0)::float8 AS average_rating,
       COUNT(*)::bigint AS review_count
FROM reviews r
WHERE r.article_id = $1 AND r.status = 'visible';

-- name: UpsertArticleReview :one
INSERT INTO reviews (user_id, article_id, rating, body, status)
VALUES ($1, $2, $3, $4, 'visible')
ON CONFLICT (user_id, article_id) DO UPDATE
SET rating = EXCLUDED.rating,
    body = EXCLUDED.body,
    status = 'visible',
    updated_at = NOW()
RETURNING id, user_id, article_id, rating, body, status, created_at, updated_at;

-- name: DeleteArticleReview :execrows
DELETE FROM reviews
WHERE article_id = $1 AND user_id = $2;

-- name: ListPlatformReviews :many
SELECT r.id, r.user_id, r.rating, r.body, r.status, r.created_at, r.updated_at,
       u.display_name
FROM reviews r
JOIN users u ON u.id = r.user_id
WHERE r.platform_id = $1 AND r.status = 'visible'
ORDER BY r.created_at DESC;

-- name: GetPlatformReviewSummary :one
SELECT COALESCE(AVG(r.rating)::float8, 0)::float8 AS average_rating,
       COUNT(*)::bigint AS review_count
FROM reviews r
WHERE r.platform_id = $1 AND r.status = 'visible';

-- name: UpsertPlatformReview :one
INSERT INTO reviews (user_id, platform_id, rating, body, status)
VALUES ($1, $2, $3, $4, 'visible')
ON CONFLICT (user_id, platform_id) DO UPDATE
SET rating = EXCLUDED.rating,
    body = EXCLUDED.body,
    status = 'visible',
    updated_at = NOW()
RETURNING id, user_id, platform_id, rating, body, status, created_at, updated_at;

-- name: DeletePlatformReview :execrows
DELETE FROM reviews
WHERE platform_id = $1 AND user_id = $2;

-- name: SetReviewStatus :execrows
UPDATE reviews
SET status = $2, updated_at = NOW()
WHERE id = $1;

-- name: ListArticleComments :many
SELECT c.id, c.article_id, c.user_id, c.parent_id, c.body, c.status,
       c.created_at, c.updated_at, u.display_name
FROM comments c
LEFT JOIN users u ON u.id = c.user_id
WHERE c.article_id = $1 AND c.status = 'visible'
ORDER BY c.created_at ASC;

-- name: GetArticleCommentParent :one
SELECT id
FROM comments
WHERE id = $1 AND article_id = $2 AND status = 'visible';

-- name: CreateArticleComment :one
INSERT INTO comments (article_id, user_id, parent_id, body)
VALUES ($1, $2, $3, $4)
RETURNING id, article_id, user_id, parent_id, body, status, created_at, updated_at;

-- name: UpdateArticleComment :one
UPDATE comments
SET body = $3, updated_at = NOW()
WHERE id = $1 AND article_id = $2 AND user_id = $4 AND status = 'visible'
RETURNING id, article_id, user_id, parent_id, body, status, created_at, updated_at;

-- name: DeleteArticleComment :execrows
UPDATE comments
SET status = 'hidden', updated_at = NOW()
WHERE id = $1 AND article_id = $2 AND user_id = $3 AND status = 'visible';

-- name: SetArticleCommentStatus :execrows
UPDATE comments
SET status = $3, updated_at = NOW()
WHERE id = $1 AND article_id = $2;
