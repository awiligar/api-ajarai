-- +goose Up
CREATE TABLE work_types (
  code TEXT PRIMARY KEY CHECK (code ~ '^[a-z][a-z0-9_]*$'),
  name JSONB NOT NULL,
  description JSONB NOT NULL,
  sort_order INT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  CONSTRAINT work_types_name_chk CHECK (is_i18n (name)),
  CONSTRAINT work_types_description_chk CHECK (is_i18n (description))
);

CREATE TABLE platform_work_types (
  platform_id UUID NOT NULL REFERENCES platforms (id) ON DELETE CASCADE,
  work_type_code TEXT NOT NULL REFERENCES work_types (code) ON UPDATE CASCADE ON DELETE RESTRICT,
  PRIMARY KEY (platform_id, work_type_code)
);

CREATE INDEX idx_platform_work_types_type ON platform_work_types (work_type_code);

-- +goose Down
DROP TABLE platform_work_types;
DROP TABLE work_types;
