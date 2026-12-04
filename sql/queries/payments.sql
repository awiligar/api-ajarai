-- name: ListActivePlans :many
SELECT id, code, name, price_idr, duration_days, is_active, created_at, updated_at
FROM plans
WHERE is_active = TRUE
ORDER BY price_idr ASC, code ASC;

-- name: GetActivePlanByCode :one
SELECT id, code, name, price_idr, duration_days, is_active, created_at, updated_at
FROM plans
WHERE code = $1 AND is_active = TRUE;

-- name: GetCheckoutUser :one
SELECT id, email, display_name, locale
FROM users
WHERE id = $1;

-- name: CreateOrder :one
INSERT INTO orders (id, user_id, plan_id, amount_idr, status, provider, expires_at)
VALUES ($1, $2, $3, $4, 'pending', 'midtrans', $5)
RETURNING id, user_id, plan_id, amount_idr, status, provider, provider_ref, paid_at, expires_at, created_at;

-- name: SetOrderProviderRef :exec
UPDATE orders
SET provider_ref = $2
WHERE id = $1;

-- name: GetOrderByProviderRef :one
SELECT o.id, o.user_id, o.plan_id, o.amount_idr, o.status, o.provider,
       o.provider_ref, o.paid_at, o.expires_at, o.created_at,
       p.duration_days
FROM orders o
JOIN plans p ON p.id = o.plan_id
WHERE o.provider = 'midtrans' AND o.provider_ref = $1;

-- name: GetOrderForUser :one
SELECT o.id, o.user_id, o.plan_id, o.amount_idr, o.status, o.provider,
       o.provider_ref, o.paid_at, o.expires_at, o.created_at,
       p.code AS plan_code, p.name AS plan_name
FROM orders o
JOIN plans p ON p.id = o.plan_id
WHERE o.id = $1 AND o.user_id = $2;

-- name: CreatePaymentEvent :exec
INSERT INTO payment_events (provider, event_id, order_id, payload)
VALUES ('midtrans', $1, $2, $3)
ON CONFLICT (provider, event_id) DO NOTHING;

-- name: UpdateOrderStatus :execrows
UPDATE orders
SET status = $2,
    paid_at = CASE WHEN $2 = 'paid' THEN COALESCE(paid_at, NOW()) ELSE paid_at END
WHERE id = $1
  AND (
    status = $2
    OR (status = 'pending' AND $2 IN ('paid', 'failed', 'expired'))
    OR (status = 'paid' AND $2 = 'refunded')
  );

-- name: RevokeMembershipByOrder :exec
UPDATE memberships
SET revoked_at = COALESCE(revoked_at, NOW())
WHERE order_id = $1;

-- name: CreateMembershipFromOrder :exec
INSERT INTO memberships (user_id, order_id, source, starts_at, ends_at)
SELECT o.user_id, o.id, 'purchase', NOW(),
       CASE
         WHEN p.duration_days IS NULL THEN NULL
         ELSE NOW() + (p.duration_days::TEXT || ' days')::INTERVAL
       END
FROM orders o
JOIN plans p ON p.id = o.plan_id
WHERE o.id = $1
  AND o.status = 'paid'
  AND NOT EXISTS (SELECT 1 FROM memberships m WHERE m.order_id = o.id);

-- name: GetActiveMembership :one
SELECT id, user_id, order_id, source, starts_at, ends_at, revoked_at, created_at
FROM memberships
WHERE user_id = $1
  AND revoked_at IS NULL
  AND starts_at <= NOW()
  AND (ends_at IS NULL OR ends_at > NOW())
ORDER BY COALESCE(ends_at, 'infinity'::TIMESTAMPTZ) DESC
LIMIT 1;
