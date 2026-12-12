-- +goose Up
CREATE TABLE categories (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
  slug TEXT NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
  name JSONB NOT NULL,
  description JSONB,
  sort_order INT NOT NULL DEFAULT 0,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  CONSTRAINT categories_name_chk CHECK (is_i18n (name)),
  CONSTRAINT categories_description_chk CHECK (
    description IS NULL
    OR is_i18n (description)
  )
);

INSERT INTO
  categories (id, slug, name, sort_order)
VALUES
  (
    '00000000-0000-4000-8000-000000000001',
    'uncategorized',
    '{"id-ID":"Tanpa Kategori","en-US":"Uncategorized"}',
    0
  );

-- +goose Down
DROP TABLE categories;
