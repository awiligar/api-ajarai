-- +goose Up
CREATE TABLE orders (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
  user_id UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
  plan_id UUID NOT NULL REFERENCES plans (id),
  amount_idr INT NOT NULL CHECK (amount_idr > 0), -- price snapshot
  status TEXT NOT NULL DEFAULT 'pending',
  provider TEXT NOT NULL,
  provider_ref TEXT,
  paid_at TIMESTAMPTZ,
  expires_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  CONSTRAINT orders_status_chk CHECK (
    status IN (
      'pending',
      'paid',
      'failed',
      'expired',
      'refunded'
    )
  ),
  CONSTRAINT orders_provider_ref_uniq UNIQUE (provider, provider_ref)
);

CREATE INDEX idx_orders_user ON orders (user_id, created_at DESC);

-- +goose Down
DROP TABLE orders;
