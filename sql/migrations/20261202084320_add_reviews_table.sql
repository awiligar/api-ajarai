-- +goose Up
CREATE TABLE reviews (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
  user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  -- exactly one target
  article_id UUID REFERENCES articles (id) ON DELETE CASCADE,
  platform_id UUID REFERENCES platforms (id) ON DELETE CASCADE,
  rating SMALLINT NOT NULL,
  body TEXT, -- optional; plain text, not markdown
  status TEXT NOT NULL DEFAULT 'visible',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  CONSTRAINT reviews_target_chk CHECK (num_nonnulls (article_id, platform_id) = 1),
  CONSTRAINT reviews_rating_chk CHECK (rating BETWEEN 1 AND 5),
  CONSTRAINT reviews_body_len_chk CHECK (
    body IS NULL
    OR char_length(body) <= 2000
  ),
  CONSTRAINT reviews_status_chk CHECK (status IN ('visible', 'hidden'))
);

-- one review per user per target (re-rating = upsert)
CREATE UNIQUE INDEX idx_reviews_user_article ON reviews (user_id, article_id)
WHERE
  article_id IS NOT NULL;

CREATE UNIQUE INDEX idx_reviews_user_platform ON reviews (user_id, platform_id)
WHERE
  platform_id IS NOT NULL;

CREATE INDEX idx_reviews_article ON reviews (article_id, created_at DESC)
WHERE
  article_id IS NOT NULL;

CREATE INDEX idx_reviews_platform ON reviews (platform_id, created_at DESC)
WHERE
  platform_id IS NOT NULL;

CREATE TABLE comments (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
  article_id UUID NOT NULL REFERENCES articles (id) ON DELETE CASCADE,
  user_id UUID REFERENCES users (id) ON DELETE SET NULL, -- NULL = deleted user, thread stays intact
  parent_id UUID REFERENCES comments (id) ON DELETE CASCADE, -- NULL = top-level
  body TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'visible',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  CONSTRAINT comments_body_chk CHECK (char_length(body) BETWEEN 1 AND 2000),
  CONSTRAINT comments_status_chk CHECK (status IN ('visible', 'hidden'))
);

CREATE INDEX idx_comments_article ON comments (article_id, created_at);

CREATE INDEX idx_comments_parent ON comments (parent_id)
WHERE
  parent_id IS NOT NULL;

-- +goose Down
DROP TABLE comments;

DROP TABLE reviews;
