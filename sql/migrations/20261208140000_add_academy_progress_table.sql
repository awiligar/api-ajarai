-- +goose Up
CREATE TABLE academy_progress (
  user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  article_id UUID NOT NULL REFERENCES articles (id) ON DELETE CASCADE,
  state JSONB NOT NULL DEFAULT '{}'::JSONB,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (user_id, article_id),
  CONSTRAINT academy_progress_state_chk CHECK (jsonb_typeof(state) = 'object')
);

CREATE INDEX idx_academy_progress_article ON academy_progress (article_id);

-- +goose Down
DROP TABLE academy_progress;
