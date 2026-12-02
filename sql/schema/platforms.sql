CREATE TABLE platforms (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
  slug TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  logo_url TEXT,
  website_url TEXT NOT NULL,
  referral_url TEXT,
  tagline JSONB NOT NULL,
  description JSONB NOT NULL,
  work_types TEXT[] NOT NULL DEFAULT '{}',
  available_in_id BOOLEAN,
  status TEXT NOT NULL DEFAULT 'draft',
  is_featured BOOLEAN NOT NULL DEFAULT FALSE,
  sort_order INT NOT NULL DEFAULT 0,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW ()
);
