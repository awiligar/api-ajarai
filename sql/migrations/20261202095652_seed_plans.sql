-- +goose Up
INSERT INTO
  plans (id, code, name, price_idr, duration_days)
VALUES
  (
    '00000000-0000-4000-8000-000000000001',
    'plus_monthly',
    '{"id-ID":"Plus bulanan","en-US":"Plus monthly"}',
    29000,
    30
  ),
  (
    '00000000-0000-4000-8000-000000000002',
    'plus_yearly',
    '{"id-ID":"Plus tahunan","en-US":"Plus yearly"}',
    199000,
    365
  );

-- +goose Down
DELETE FROM plans
WHERE id IN (
  '00000000-0000-4000-8000-000000000001',
  '00000000-0000-4000-8000-000000000002'
);
