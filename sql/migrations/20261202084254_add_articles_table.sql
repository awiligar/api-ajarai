-- +goose Up
CREATE TABLE articles (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
  kind TEXT NOT NULL, -- blog | academy
  slug TEXT NOT NULL,
  schema_version TEXT NOT NULL DEFAULT '1.0',

  title JSONB NOT NULL, -- {"id-ID": "...", "en-US": "..."}
  summary JSONB NOT NULL,
  description JSONB,
  cover_url TEXT,

  -- optional unlisted YouTube video shown at the top (store the ID only)
  youtube_id TEXT,

  -- blog: i18n markdown {"id-ID": "# ...", "en-US": "# ..."}
  body_md JSONB,
  -- academy: ordered array of blocks (text fields inside blocks are i18n)
  blocks JSONB,
  estimated_minutes INT NOT NULL DEFAULT 0,
  tags TEXT[] NOT NULL DEFAULT '{}',
  difficulty TEXT NOT NULL DEFAULT '',
  show_progress BOOLEAN NOT NULL DEFAULT TRUE,
  allow_interaction BOOLEAN NOT NULL DEFAULT TRUE,
  excerpt JSONB,

  -- optional link to a platform (for a referral CTA at the bottom of the article)
  platform_id UUID REFERENCES platforms (id) ON DELETE SET NULL,
  category_id UUID NOT NULL DEFAULT '00000000-0000-4000-8000-000000000001' REFERENCES categories (id) ON DELETE RESTRICT,

  status TEXT NOT NULL DEFAULT 'draft',
  is_featured BOOLEAN NOT NULL DEFAULT FALSE,
  sort_order INT NOT NULL DEFAULT 0,
  published_at TIMESTAMPTZ,
  author_id UUID REFERENCES users (id) ON DELETE SET NULL,
  access TEXT NOT NULL DEFAULT 'free',

  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),

  CONSTRAINT articles_kind_slug_uniq UNIQUE (kind, slug),
  CONSTRAINT articles_kind_chk CHECK (kind IN ('blog', 'academy')),
  CONSTRAINT articles_status_chk CHECK (status IN ('draft', 'published', 'hidden')),
  CONSTRAINT articles_title_chk CHECK (is_i18n (title)),
  CONSTRAINT articles_summary_chk CHECK (is_i18n (summary)),
  CONSTRAINT articles_excerpt_chk CHECK (excerpt IS NULL OR is_i18n (excerpt)),
  CONSTRAINT articles_description_chk CHECK (description IS NULL OR is_i18n (description)),
  CONSTRAINT articles_slug_chk CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
  CONSTRAINT articles_estimated_minutes_chk CHECK (estimated_minutes >= 0),
  CONSTRAINT articles_access_chk CHECK (
    (kind = 'blog' AND access = 'free')
    OR
    (kind = 'academy' AND access IN ('free', 'plus'))
  ),
  -- exactly the right body for the kind
  CONSTRAINT articles_body_chk CHECK (
    (kind = 'blog' AND body_md IS NOT NULL AND is_i18n (body_md) AND blocks IS NULL)
    OR
    (kind = 'academy' AND blocks IS NOT NULL AND jsonb_typeof(blocks) = 'array' AND body_md IS NULL)
  )
);

CREATE INDEX idx_articles_listing ON articles (kind, status, is_featured DESC, sort_order, published_at DESC);
CREATE INDEX idx_articles_category ON articles (category_id, kind, status, is_featured DESC, sort_order, published_at DESC);

-- +goose Down
DROP TABLE articles;
