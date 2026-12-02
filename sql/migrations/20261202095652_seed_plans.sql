-- +goose Up
INSERT INTO
  plans (code, name, price_idr, duration_days)
VALUES
  (
    'plus_monthly',
    '{"id":"Plus bulanan","en":"Plus monthly"}',
    29000,
    30
  ),
  (
    'plus_yearly',
    '{"id":"Plus tahunan","en":"Plus yearly"}',
    199000,
    365
  );

-- +goose Down
DELETE FROM plans
WHERE
  code IN ('plus_monthly', 'plus_yearly');
