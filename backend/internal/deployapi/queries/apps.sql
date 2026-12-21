-- name: LockOwner :exec
-- Serializes deploys and deletes of one owner inside a transaction, so two parallel
-- requests can't both pass the app limit.
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg(owner_key)::text, 0));

-- name: GetLiveApp :one
SELECT id, owner_id, owner_name, name, created_at, deleted_at
FROM apps
WHERE owner_id = @owner_id AND name = @name AND deleted_at IS NULL;

-- name: CountLiveApps :one
SELECT count(*) FROM apps WHERE owner_id = @owner_id AND deleted_at IS NULL;

-- name: CreateApp :one
INSERT INTO apps (owner_id, owner_name, name)
VALUES (@owner_id, @owner_name, @name)
RETURNING id, owner_id, owner_name, name, created_at, deleted_at;

-- name: NextRevision :one
SELECT (COALESCE(max(revision), 0) + 1)::integer AS next FROM revisions WHERE app_id = @app_id;

-- name: CreateRevision :one
INSERT INTO revisions (app_id, revision, spec, created_by)
VALUES (@app_id, @revision, @spec, @created_by)
RETURNING app_id, revision, spec, created_by, created_at, status, status_message, url;

-- name: SetRevisionStatus :exec
UPDATE revisions SET status = @status, status_message = @status_message, url = @url
WHERE app_id = @app_id AND revision = @revision;

-- name: ListLiveApps :many
SELECT a.name, a.owner_name, a.created_at, r.revision, r.status, r.status_message,
       r.created_at AS updated_at, r.url,
       COALESCE(e.phase, '')::text AS phase, COALESCE(e.message, '')::text AS phase_message
FROM apps a
JOIN LATERAL (
    SELECT revision, status, status_message, created_at, url
    FROM revisions WHERE app_id = a.id ORDER BY revision DESC LIMIT 1
) r ON true
LEFT JOIN LATERAL (
    SELECT phase, message FROM revision_events
    WHERE app_id = a.id AND revision = r.revision ORDER BY id DESC LIMIT 1
) e ON true
WHERE a.owner_id = @owner_id AND a.deleted_at IS NULL
ORDER BY a.name;

-- name: ListRevisions :many
SELECT revision, status, status_message, created_at
FROM revisions WHERE app_id = @app_id
ORDER BY revision DESC
LIMIT 20;

-- name: GetRevision :one
SELECT app_id, revision, spec, created_by, created_at, status, status_message, url
FROM revisions WHERE app_id = @app_id AND revision = @revision;

-- name: MarkAppDeleted :exec
UPDATE apps SET deleted_at = now() WHERE id = @id AND deleted_at IS NULL;

-- name: InsertAuditEvent :exec
INSERT INTO audit_events (actor_id, actor_name, action, app, revision, outcome, detail)
VALUES (@actor_id, @actor_name, @action, @app, @revision, @outcome, @detail);

-- name: DeleteApp :exec
-- Removes an app whose first deploy didn't go through, so it doesn't hold a slot of the app limit.
DELETE FROM apps WHERE id = @id;
