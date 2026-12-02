-- +goose Up

-- Reusable i18n guard: {"id": "...", "en": "..."}
-- +goose StatementBegin
CREATE FUNCTION is_i18n (v JSONB) RETURNS BOOLEAN
LANGUAGE SQL IMMUTABLE STRICT AS $$
  SELECT jsonb_typeof(v) = 'object' AND v ? 'id' AND v ? 'en'
$$;
-- +goose StatementEnd

CREATE TABLE platforms (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
  slug TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  logo_url TEXT,
  website_url TEXT NOT NULL,
  referral_url TEXT, -- NULL = no program, link falls back to website_url

  tagline JSONB NOT NULL,
  description JSONB NOT NULL,

  -- curated hint for the platform listing page (jobs carry their own work_type)
  work_types TEXT[] NOT NULL DEFAULT '{}',
  available_in_id BOOLEAN, -- NULL = unknown

  status TEXT NOT NULL DEFAULT 'draft',
  is_featured BOOLEAN NOT NULL DEFAULT FALSE,
  sort_order INT NOT NULL DEFAULT 0,

  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),

  CONSTRAINT platforms_status_chk CHECK (status IN ('draft', 'active', 'hidden')),
  CONSTRAINT platforms_tagline_chk CHECK (is_i18n (tagline)),
  CONSTRAINT platforms_description_chk CHECK (is_i18n (description))
);

CREATE INDEX idx_platforms_listing ON platforms (status, is_featured DESC, sort_order);

-- Click tracking for platforms now, jobs later (job_id added in migration 2)
CREATE TABLE referral_clicks (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
  platform_id UUID NOT NULL REFERENCES platforms (id) ON DELETE CASCADE,
  user_id UUID REFERENCES users (id) ON DELETE SET NULL, -- NULL = anonymous
  locale TEXT NOT NULL DEFAULT 'id',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW ()
);

CREATE INDEX idx_referral_clicks_platform ON referral_clicks (platform_id, created_at);

-- +goose Down
DROP TABLE referral_clicks;
DROP TABLE platforms;
DROP FUNCTION is_i18n (JSONB);
