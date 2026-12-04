-- +goose Up
CREATE TABLE jobs (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
  platform_id UUID NOT NULL REFERENCES platforms (id) ON DELETE CASCADE,
  slug TEXT NOT NULL UNIQUE,
  title JSONB NOT NULL,
  description JSONB NOT NULL,
  work_type TEXT NOT NULL,
  -- structured pay (all nullable: "varies" = leave NULL)
  pay_min NUMERIC(12, 2),
  pay_max NUMERIC(12, 2),
  pay_currency TEXT, -- 'USD', 'IDR'
  pay_unit TEXT, -- hour | task | month | project
  apply_url TEXT, -- NULL = use platform referral/website link
  status TEXT NOT NULL DEFAULT 'draft',
  expires_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  CONSTRAINT jobs_status_chk CHECK (status IN ('draft', 'active', 'closed')),
  CONSTRAINT jobs_title_chk CHECK (is_i18n (title)),
  CONSTRAINT jobs_description_chk CHECK (is_i18n (description)),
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

CREATE INDEX idx_jobs_platform_id ON jobs (platform_id);

CREATE INDEX idx_jobs_listing ON jobs (status, created_at DESC);

CREATE INDEX idx_jobs_work_type ON jobs (work_type);

ALTER TABLE referral_clicks
ADD COLUMN job_id UUID REFERENCES jobs (id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE referral_clicks
DROP COLUMN job_id;

DROP TABLE jobs;
