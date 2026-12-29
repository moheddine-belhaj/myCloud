-- +goose Up

-- Invite requests (M8): people ask for an account from /register; an admin accepts
-- (an invite is created and linked here) or declines. Formats match the form and
-- deployspec: username and project are 3-20 lowercase letters or digits, starting
-- with a letter; reserved names are refused in Go. Only one open request per email.
-- Kept as the Privacy Policy says: deleted once the invite is used, otherwise at the
-- latest 180 days after the decision (or after the request, if never decided).
CREATE TABLE invite_requests (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    full_name   text        NOT NULL,
    email       text        NOT NULL,
    username    text        NOT NULL,
    project     text        NOT NULL,
    description text        NOT NULL,
    stack       text        NOT NULL,
    repo        text,
    status      text        NOT NULL DEFAULT 'pending',
    created_at  timestamptz NOT NULL DEFAULT now(),
    decided_at  timestamptz,
    decided_by  uuid        REFERENCES users (id) ON DELETE SET NULL,
    invite_id   uuid        REFERENCES invites (id) ON DELETE SET NULL,
    CONSTRAINT invite_requests_full_name_length   CHECK (char_length(full_name) BETWEEN 2 AND 100),
    CONSTRAINT invite_requests_email_lowercase    CHECK (email = lower(email)),
    CONSTRAINT invite_requests_username_format    CHECK (username ~ '^[a-z][a-z0-9]{2,19}$'),
    CONSTRAINT invite_requests_project_format     CHECK (project ~ '^[a-z][a-z0-9]{2,19}$'),
    CONSTRAINT invite_requests_description_length CHECK (char_length(description) BETWEEN 10 AND 1000),
    CONSTRAINT invite_requests_stack_valid        CHECK (stack IN ('node', 'node-pg', 'next', 'other')),
    CONSTRAINT invite_requests_repo_length        CHECK (repo IS NULL OR char_length(repo) <= 200),
    CONSTRAINT invite_requests_status_valid       CHECK (status IN ('pending', 'accepted', 'declined')),
    CONSTRAINT invite_requests_decided            CHECK ((status = 'pending') = (decided_at IS NULL))
);
CREATE UNIQUE INDEX invite_requests_pending_email_key ON invite_requests (email) WHERE status = 'pending';
CREATE INDEX invite_requests_status_created_idx ON invite_requests (status, created_at);

-- +goose Down
DROP TABLE invite_requests;
