-- +goose Up
CREATE TABLE payment_events (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
  provider TEXT NOT NULL,
  event_id TEXT NOT NULL,
  order_id UUID REFERENCES orders (id) ON DELETE SET NULL,
  payload JSONB NOT NULL,
  received_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  CONSTRAINT payment_events_uniq UNIQUE (provider, event_id)
);

-- +goose Down
DROP TABLE payment_events;
