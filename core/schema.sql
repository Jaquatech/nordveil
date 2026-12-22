CREATE TABLE IF NOT EXISTS apis (
    id               bigserial PRIMARY KEY,
    slug             text NOT NULL UNIQUE,
    name             text NOT NULL,
    fields           jsonb NOT NULL,
    released_fields  jsonb,
    schema_version   integer NOT NULL DEFAULT 0,
    created_at       timestamptz NOT NULL DEFAULT now(),
    released_at      timestamptz
);

CREATE TABLE IF NOT EXISTS api_tokens (
    id          bigserial PRIMARY KEY,
    api_id      bigint NOT NULL REFERENCES apis(id) ON DELETE CASCADE,
    label       text NOT NULL,
    token_hash  text NOT NULL UNIQUE,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS reports (
    id          bigserial PRIMARY KEY,
    name        text NOT NULL,
    api_slug    text NOT NULL REFERENCES apis(slug) ON DELETE CASCADE,
    definition  jsonb NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS dashboards (
    id          bigserial PRIMARY KEY,
    name        text NOT NULL,
    definition  jsonb NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS users (
    id             bigserial PRIMARY KEY,
    username       text NOT NULL UNIQUE,
    password_hash  text NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now()
);

-- Existing users keep admin: the default fills the new column.
ALTER TABLE users ADD COLUMN IF NOT EXISTS role text NOT NULL DEFAULT 'admin'
    CHECK (role IN ('admin', 'reporter', 'viewer'));
ALTER TABLE users ADD COLUMN IF NOT EXISTS name text NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS sessions (
    token_hash  text PRIMARY KEY,
    user_id     bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at  timestamptz NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);

-- Anonymization checks: templates (a check to run again) and saved results (counts only, no record values).
-- Saved results have no foreign key to apis, so the history survives an API delete.
CREATE TABLE IF NOT EXISTS anon_templates (
    id          bigserial PRIMARY KEY,
    name        text NOT NULL,
    api_slug    text NOT NULL REFERENCES apis(slug) ON DELETE CASCADE,
    definition  jsonb NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS anon_runs (
    id           bigserial PRIMARY KEY,
    name         text NOT NULL,
    template_id  bigint,
    api_slug     text NOT NULL,
    definition   jsonb NOT NULL,
    result       jsonb NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);

-- Data quality checks: the same two tables. Templates go with their API; saved results (counts only) stay.
CREATE TABLE IF NOT EXISTS dq_templates (
    id          bigserial PRIMARY KEY,
    name        text NOT NULL,
    api_slug    text NOT NULL REFERENCES apis(slug) ON DELETE CASCADE,
    definition  jsonb NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS dq_runs (
    id           bigserial PRIMARY KEY,
    name         text NOT NULL,
    template_id  bigint,
    api_slug     text NOT NULL,
    definition   jsonb NOT NULL,
    result       jsonb NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);
