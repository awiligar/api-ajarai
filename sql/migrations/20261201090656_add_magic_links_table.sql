-- +goose Up
CREATE TABLE magic_links (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
  email TEXT NOT NULL,
  token_hash TEXT NOT NULL UNIQUE,
  expires_at TIMESTAMPTZ NOT NULL,
  used_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  CONSTRAINT magic_links_email_lower_chk CHECK (email = lower(email))
);

CREATE INDEX idx_magic_links_email ON magic_links (email, created_at DESC);

-- +goose Down
DROP TABLE magic_links;
