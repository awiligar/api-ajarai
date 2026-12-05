-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION is_i18n_array (v JSONB) RETURNS BOOLEAN
LANGUAGE SQL IMMUTABLE STRICT AS $$
  SELECT CASE
    WHEN jsonb_typeof(v) <> 'array' THEN FALSE
    ELSE NOT EXISTS (
      SELECT 1
      FROM jsonb_array_elements(v) AS elements(item)
      WHERE jsonb_typeof(item) IS DISTINCT FROM 'object'
        OR jsonb_object_length(item) IS DISTINCT FROM 2
        OR NOT (item ? 'id-ID')
        OR NOT (item ? 'en-US')
        OR jsonb_typeof(item -> 'id-ID') IS DISTINCT FROM 'string'
        OR btrim(item ->> 'id-ID') IS NULL OR btrim(item ->> 'id-ID') = ''
        OR jsonb_typeof(item -> 'en-US') IS DISTINCT FROM 'string'
        OR btrim(item ->> 'en-US') IS NULL OR btrim(item ->> 'en-US') = ''
    )
  END
$$;
-- +goose StatementEnd

CREATE TABLE jobs (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
  platform_id UUID NOT NULL REFERENCES platforms (id) ON DELETE CASCADE,
  slug TEXT NOT NULL UNIQUE,
  title JSONB NOT NULL,
  about JSONB NOT NULL,
  requirements JSONB NOT NULL DEFAULT '[]'::jsonb,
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

CREATE INDEX idx_jobs_platform_id ON jobs (platform_id);

CREATE INDEX idx_jobs_listing ON jobs (status, created_at DESC);

CREATE INDEX idx_jobs_work_type ON jobs (work_type);

CREATE TABLE tags (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
  slug TEXT NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
  name JSONB NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  CONSTRAINT tags_name_chk CHECK (is_i18n (name))
);

CREATE TABLE job_tags (
  job_id UUID NOT NULL REFERENCES jobs (id) ON DELETE CASCADE,
  tag_id UUID NOT NULL REFERENCES tags (id) ON DELETE RESTRICT,
  PRIMARY KEY (job_id, tag_id)
);

CREATE INDEX idx_job_tags_tag_id ON job_tags (tag_id, job_id);

INSERT INTO tags (slug, name)
VALUES (
  'no-degree',
  '{"id-ID":"Tidak memerlukan gelar","en-US":"No degree required"}'::jsonb
);

ALTER TABLE referral_clicks
ADD COLUMN job_id UUID REFERENCES jobs (id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE referral_clicks
DROP COLUMN job_id;

DROP TABLE job_tags;
DROP TABLE tags;
DROP TABLE jobs;
DROP FUNCTION is_i18n_array (JSONB);
