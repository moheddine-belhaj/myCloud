-- +goose Up

-- apps: one row per tenant app (namespace t-<owner_name>-<name>). A deleted app keeps its
-- row with deleted_at set, so its history stays; the name can then be used again.
CREATE TABLE apps (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id   uuid NOT NULL,                 -- auth user id (X-User-Id); no FK: auth has its own database
    owner_name text NOT NULL,                 -- username (X-User-Name), never changes
    name       text NOT NULL,                 -- app name from the spec
    created_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz
);
CREATE UNIQUE INDEX apps_live_name_key ON apps (owner_name, name) WHERE deleted_at IS NULL;
CREATE INDEX apps_owner_live_idx ON apps (owner_id) WHERE deleted_at IS NULL;

-- revisions: every deploy of an app, with the full spec (defaults filled in, never secret
-- values) and what the deployer answered.
CREATE TABLE revisions (
    app_id         uuid NOT NULL REFERENCES apps (id) ON DELETE CASCADE,
    revision       integer NOT NULL CHECK (revision > 0),
    spec           jsonb NOT NULL,
    created_by     uuid NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    status         text NOT NULL DEFAULT 'pending'
                   CHECK (status IN ('pending', 'applied', 'rejected', 'failed')),
    status_message text NOT NULL DEFAULT '',
    PRIMARY KEY (app_id, revision)
);

-- audit_events: who deployed or deleted what, and how it ended. Also logged (Loki).
CREATE TABLE audit_events (
    id         bigserial PRIMARY KEY,
    at         timestamptz NOT NULL DEFAULT now(),
    actor_id   uuid NOT NULL,
    actor_name text NOT NULL,
    action     text NOT NULL CHECK (action IN ('deploy', 'delete')),
    app        text NOT NULL,
    revision   integer,
    outcome    text NOT NULL,
    detail     text NOT NULL DEFAULT ''
);
CREATE INDEX audit_events_actor_idx ON audit_events (actor_id, at DESC);

-- +goose Down
DROP TABLE audit_events;
DROP TABLE revisions;
DROP TABLE apps;
