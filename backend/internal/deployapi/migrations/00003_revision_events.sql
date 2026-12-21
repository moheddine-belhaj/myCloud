-- +goose Up

-- revision_events: the live phase of each revision as the deployer reports it (M7 PR 5b). One row
-- per change, written by the status follower; the newest row is the revision's current phase.
CREATE TABLE revision_events (
    id       bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    app_id   uuid NOT NULL,
    revision integer NOT NULL,
    phase    text NOT NULL
             CHECK (phase IN ('pending', 'building', 'starting', 'running', 'failed', 'deleted')),
    message  text NOT NULL DEFAULT '',
    at       timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (app_id, revision) REFERENCES revisions (app_id, revision) ON DELETE CASCADE
);
CREATE INDEX revision_events_revision_idx ON revision_events (app_id, revision, id);

-- +goose Down
DROP TABLE revision_events;
