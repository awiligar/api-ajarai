-- +goose Up
CREATE TABLE users (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid (),

  -- auth identity
  email TEXT NOT NULL UNIQUE,
  role TEXT NOT NULL DEFAULT 'user',
  last_login_at TIMESTAMPTZ,

  -- profile (all optional, filled in later via a profile form)
  display_name TEXT,
  bio TEXT,
  country_code TEXT, -- ISO 3166-1 alpha-2, e.g. 'ID'
  timezone TEXT, -- IANA, e.g. 'Asia/Jakarta'
  locale TEXT NOT NULL DEFAULT 'id-ID', -- UI + magic-link email locale

  -- techy links (stored as handles/URLs, not verified)
  github_username TEXT,
  x_username TEXT,
  linkedin_url TEXT,
  website_url TEXT,

  -- free-form tech stack / skills, e.g. {'go','python','sql'}
  skills TEXT[] NOT NULL DEFAULT '{}',

  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),

  CONSTRAINT users_role_chk CHECK (role IN ('user', 'admin')),
  CONSTRAINT users_locale_chk CHECK (locale IN ('id-ID', 'en-US')),
  CONSTRAINT users_email_lower_chk CHECK (email = lower(email)),
  CONSTRAINT users_bio_len_chk CHECK (bio IS NULL OR char_length(bio) <= 500),
  CONSTRAINT users_country_chk CHECK (country_code IS NULL OR country_code ~ '^[A-Z]{2}$'),
  -- GitHub rules: 1-39 chars, alphanumeric or single hyphens, no leading/trailing hyphen
  CONSTRAINT users_github_chk CHECK (
    github_username IS NULL
    OR (char_length(github_username) <= 39 AND github_username ~ '^[A-Za-z0-9]+(-[A-Za-z0-9]+)*$')
  ),
  CONSTRAINT users_x_chk CHECK (x_username IS NULL OR x_username ~ '^[A-Za-z0-9_]{1,15}$')
);

CREATE INDEX idx_users_github_username ON users (lower(github_username))
  WHERE github_username IS NOT NULL;

-- +goose Down
DROP TABLE users;
