-- +goose Up
CREATE TABLE articles (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
  kind TEXT NOT NULL, -- blog | academy
  slug TEXT NOT NULL,

  title JSONB NOT NULL, -- {"id-ID": "...", "en-US": "..."}
  summary JSONB NOT NULL,
  cover_url TEXT,

  -- optional unlisted YouTube video shown at the top (store the ID only)
  youtube_id TEXT,

  -- blog: i18n markdown {"id-ID": "# ...", "en-US": "# ..."}
  body_md JSONB,
  -- academy: ordered array of blocks (text fields inside blocks are i18n)
  blocks JSONB,

  -- optional link to a platform (for a referral CTA at the bottom of the article)
  platform_id UUID REFERENCES platforms (id) ON DELETE SET NULL,

  status TEXT NOT NULL DEFAULT 'draft',
  is_featured BOOLEAN NOT NULL DEFAULT FALSE,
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
  CONSTRAINT articles_slug_chk CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
  CONSTRAINT articles_access_chk CHECK (access IN ('free', 'plus')),
  -- exactly the right body for the kind
  CONSTRAINT articles_body_chk CHECK (
    (kind = 'blog' AND body_md IS NOT NULL AND is_i18n (body_md) AND blocks IS NULL)
    OR
    (kind = 'academy' AND blocks IS NOT NULL AND jsonb_typeof(blocks) = 'array' AND body_md IS NULL)
  )
);

CREATE INDEX idx_articles_listing ON articles (kind, status, published_at DESC);

-- +goose Down
DROP TABLE articles;
