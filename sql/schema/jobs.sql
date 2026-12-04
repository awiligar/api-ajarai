CREATE TABLE jobs (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
  platform_id UUID NOT NULL REFERENCES platforms (id) ON DELETE CASCADE,
  slug TEXT NOT NULL UNIQUE,
  title JSONB NOT NULL,
  about JSONB NOT NULL,
  requirements JSONB NOT NULL DEFAULT '[]'::jsonb,
  work_type TEXT NOT NULL,
  pay_min NUMERIC(12, 2),
  pay_max NUMERIC(12, 2),
  pay_currency TEXT,
  pay_unit TEXT,
  apply_url TEXT,
  status TEXT NOT NULL DEFAULT 'draft',
  expires_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  CONSTRAINT jobs_status_chk CHECK (status IN ('draft', 'active', 'closed')),
  CONSTRAINT jobs_title_chk CHECK (is_i18n (title)),
  CONSTRAINT jobs_about_chk CHECK (is_i18n (about)),
  CONSTRAINT jobs_requirements_chk CHECK (is_i18n_array (requirements)),
  CONSTRAINT jobs_platform_work_type_fk
    FOREIGN KEY (platform_id, work_type)
    REFERENCES platform_work_types (platform_id, work_type_code)
    ON UPDATE CASCADE ON DELETE RESTRICT,
  CONSTRAINT jobs_pay_unit_chk CHECK (pay_unit IN ('hour', 'task', 'month', 'project')),
  CONSTRAINT jobs_pay_range_chk CHECK (
    pay_max IS NULL
    OR pay_min IS NULL
    OR pay_max >= pay_min
  )
);

CREATE INDEX idx_jobs_work_type ON jobs (work_type);
