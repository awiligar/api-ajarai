CREATE TABLE platforms (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
  slug TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  alternate_name TEXT,
  parent_company TEXT,
  business_model TEXT,
  logo_url TEXT,
  website_url TEXT NOT NULL,
  referral_url TEXT,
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
