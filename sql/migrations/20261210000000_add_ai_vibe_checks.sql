-- +goose Up
CREATE TABLE ai_vibe_checks (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  slug TEXT NOT NULL UNIQUE,
  title JSONB NOT NULL,
  prompt JSONB NOT NULL,
  response_a JSONB NOT NULL,
  response_b JSONB NOT NULL,
  model_a TEXT NOT NULL,
  model_b TEXT NOT NULL,
  pseudonym_a TEXT NOT NULL,
  pseudonym_b TEXT NOT NULL,
  image_url TEXT,
  status TEXT NOT NULL DEFAULT 'draft',
  published_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT ai_vibe_checks_slug_chk CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
  CONSTRAINT ai_vibe_checks_title_chk CHECK (is_i18n(title)),
  CONSTRAINT ai_vibe_checks_prompt_chk CHECK (is_i18n(prompt)),
  CONSTRAINT ai_vibe_checks_response_a_chk CHECK (is_i18n(response_a)),
  CONSTRAINT ai_vibe_checks_response_b_chk CHECK (is_i18n(response_b)),
  CONSTRAINT ai_vibe_checks_model_a_chk CHECK (char_length(btrim(model_a)) BETWEEN 1 AND 120),
  CONSTRAINT ai_vibe_checks_model_b_chk CHECK (char_length(btrim(model_b)) BETWEEN 1 AND 120),
  CONSTRAINT ai_vibe_checks_pseudonym_a_chk CHECK (char_length(btrim(pseudonym_a)) BETWEEN 1 AND 120),
  CONSTRAINT ai_vibe_checks_pseudonym_b_chk CHECK (char_length(btrim(pseudonym_b)) BETWEEN 1 AND 120),
  CONSTRAINT ai_vibe_checks_pseudonyms_distinct_chk CHECK (lower(btrim(pseudonym_a)) <> lower(btrim(pseudonym_b))),
  CONSTRAINT ai_vibe_checks_status_chk CHECK (status IN ('draft', 'published', 'hidden')),
  CONSTRAINT ai_vibe_checks_published_at_chk CHECK (
    (status = 'published' AND published_at IS NOT NULL)
    OR (status <> 'published')
  )
);

CREATE TABLE ai_vibe_check_votes (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  check_id UUID NOT NULL REFERENCES ai_vibe_checks(id) ON DELETE CASCADE,
  locale TEXT NOT NULL,
  voter_hash TEXT NOT NULL,
  choice TEXT NOT NULL,
  flags_a TEXT[] NOT NULL DEFAULT '{}',
  flags_b TEXT[] NOT NULL DEFAULT '{}',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT ai_vibe_check_votes_locale_chk CHECK (locale IN ('id-ID', 'en-US')),
  CONSTRAINT ai_vibe_check_votes_voter_hash_chk CHECK (voter_hash ~ '^[0-9a-f]{64}$'),
  CONSTRAINT ai_vibe_check_votes_choice_chk CHECK (choice IN (
    'a_much_more_human',
    'a_more_human',
    'a_slightly_more_human',
    'no_difference',
    'b_slightly_more_human',
    'b_more_human',
    'b_much_more_human'
  )),
  CONSTRAINT ai_vibe_check_votes_flags_a_chk CHECK (
    flags_a <@ ARRAY['does_not_sound_human', 'sounds_like_a_template', 'vague_or_generic', 'too_perfect']::TEXT[]
  ),
  CONSTRAINT ai_vibe_check_votes_flags_b_chk CHECK (
    flags_b <@ ARRAY['does_not_sound_human', 'sounds_like_a_template', 'vague_or_generic', 'too_perfect']::TEXT[]
  ),
  CONSTRAINT ai_vibe_check_votes_voter_uniq UNIQUE (check_id, locale, voter_hash)
);

-- +goose Down
DROP TABLE ai_vibe_check_votes;
DROP TABLE ai_vibe_checks;
