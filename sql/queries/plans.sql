-- name: ListPlans :many
SELECT id, code, name, price_idr, duration_days, is_active, created_at, updated_at
FROM plans
ORDER BY price_idr ASC, code ASC;

-- name: GetPlanByID :one
SELECT id, code, name, price_idr, duration_days, is_active, created_at, updated_at
FROM plans
WHERE id = $1;

-- name: GetPlanForUpdate :one
SELECT id, code, name, price_idr, duration_days, is_active, created_at, updated_at
FROM plans
WHERE id = $1
FOR UPDATE;

-- name: CreatePlan :one
INSERT INTO plans (code, name, price_idr, duration_days, is_active)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, code, name, price_idr, duration_days, is_active, created_at, updated_at;

-- name: UpdatePlan :one
UPDATE plans
SET name = $2,
    price_idr = $3,
    duration_days = $4,
    is_active = $5,
    updated_at = NOW()
WHERE id = $1
RETURNING id, code, name, price_idr, duration_days, is_active, created_at, updated_at;

-- name: DeactivatePlan :execrows
UPDATE plans
SET is_active = FALSE,
    updated_at = NOW()
WHERE id = $1;
