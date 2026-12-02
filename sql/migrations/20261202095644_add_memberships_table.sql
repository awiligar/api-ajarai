-- +goose Up
CREATE TABLE memberships (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
  user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  order_id UUID UNIQUE REFERENCES orders (id) ON DELETE SET NULL,
  source TEXT NOT NULL DEFAULT 'purchase',
  starts_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  ends_at TIMESTAMPTZ, -- NULL = lifetime
  revoked_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  CONSTRAINT memberships_source_chk CHECK (source IN ('purchase', 'admin', 'promo')),
  CONSTRAINT memberships_range_chk CHECK (
    ends_at IS NULL
    OR ends_at > starts_at
  )
);

CREATE INDEX idx_memberships_user ON memberships (user_id, ends_at);

-- +goose Down
DROP TABLE memberships;
