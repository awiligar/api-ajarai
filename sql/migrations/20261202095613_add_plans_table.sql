-- +goose Up
CREATE TABLE plans (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
  code TEXT NOT NULL UNIQUE,
  name JSONB NOT NULL,
  price_idr INT NOT NULL CHECK (price_idr > 0),
  duration_days INT CHECK (
    duration_days IS NULL
    OR duration_days > 0
  ), -- NULL = lifetime
  is_active BOOLEAN NOT NULL DEFAULT TRUE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  CONSTRAINT plans_name_chk CHECK (is_i18n (name))
);

-- +goose Down
DROP TABLE plans;
