-- +goose Up

-- Reusable i18n guard: {"id-ID": "...", "en-US": "..."}
-- +goose StatementBegin
CREATE FUNCTION is_i18n (v JSONB) RETURNS BOOLEAN
LANGUAGE SQL IMMUTABLE STRICT AS $$
  SELECT CASE
    WHEN jsonb_typeof(v) IS DISTINCT FROM 'object' THEN FALSE
    WHEN (SELECT count(*) FROM jsonb_object_keys(v)) <> 2 THEN FALSE
    ELSE v ? 'id-ID'
      AND v ? 'en-US'
      AND jsonb_typeof(v -> 'id-ID') = 'string'
      AND btrim(v ->> 'id-ID') <> ''
      AND jsonb_typeof(v -> 'en-US') = 'string'
      AND btrim(v ->> 'en-US') <> ''
  END
$$;
-- +goose StatementEnd

CREATE TABLE platforms (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
  slug TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  alternate_name TEXT,
  parent_company TEXT,
  business_model TEXT,
  logo_url TEXT,
  website_url TEXT NOT NULL,
  referral_url TEXT, -- NULL = no program, link falls back to website_url

  tagline JSONB NOT NULL,
  overview JSONB NOT NULL,

  rating_source TEXT,
  rating_score NUMERIC(3, 2),
  rating_review_count INT,
  rating_url TEXT,
  rating_as_of DATE,

  typical_pay_amount NUMERIC(12, 2),
  typical_pay_currency TEXT,
  typical_pay_unit TEXT,
  typical_pay_sample_size INT,
  typical_pay_as_of DATE,

  status TEXT NOT NULL DEFAULT 'draft',
  is_featured BOOLEAN NOT NULL DEFAULT FALSE,
  sort_order INT NOT NULL DEFAULT 0,

  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),

  CONSTRAINT platforms_status_chk CHECK (status IN ('draft', 'active', 'hidden')),
  CONSTRAINT platforms_tagline_chk CHECK (is_i18n (tagline)),
  CONSTRAINT platforms_overview_chk CHECK (is_i18n (overview)),
  CONSTRAINT platforms_rating_chk CHECK (
    (rating_source IS NULL AND rating_score IS NULL AND rating_review_count IS NULL
      AND rating_url IS NULL AND rating_as_of IS NULL)
    OR
    (rating_source IS NOT NULL AND btrim(rating_source) <> ''
      AND rating_score IS NOT NULL AND rating_score BETWEEN 0 AND 5
      AND (rating_review_count IS NULL OR rating_review_count >= 0))
  ),
  CONSTRAINT platforms_typical_pay_chk CHECK (
    (typical_pay_amount IS NULL AND typical_pay_currency IS NULL AND typical_pay_unit IS NULL
      AND typical_pay_sample_size IS NULL AND typical_pay_as_of IS NULL)
    OR
    (typical_pay_amount IS NOT NULL AND typical_pay_amount > 0
      AND typical_pay_currency IS NOT NULL AND typical_pay_currency ~ '^[A-Z]{3}$'
      AND typical_pay_unit IS NOT NULL
      AND typical_pay_unit IN ('hour', 'task', 'month', 'project')
      AND (typical_pay_sample_size IS NULL OR typical_pay_sample_size > 0))
  )
);

CREATE INDEX idx_platforms_listing ON platforms (status, is_featured DESC, sort_order);

-- Click tracking for platforms now, jobs later (job_id added in migration 2)
CREATE TABLE referral_clicks (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
  platform_id UUID NOT NULL REFERENCES platforms (id) ON DELETE CASCADE,
  user_id UUID REFERENCES users (id) ON DELETE SET NULL, -- NULL = anonymous
  locale TEXT NOT NULL DEFAULT 'id-ID',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  CONSTRAINT referral_clicks_locale_chk CHECK (locale IN ('id-ID', 'en-US'))
);

CREATE INDEX idx_referral_clicks_platform ON referral_clicks (platform_id, created_at);

-- +goose Down
DROP TABLE referral_clicks;
DROP TABLE platforms;
DROP FUNCTION is_i18n (JSONB);
