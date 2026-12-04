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
