-- name: ListFollowedApps :many
-- Every live app whose latest revision reached the deployer: the status follower watches these.
SELECT a.id, a.owner_name, a.name, r.revision, r.created_at
FROM apps a
JOIN LATERAL (
    SELECT revision, status, created_at
    FROM revisions WHERE app_id = a.id ORDER BY revision DESC LIMIT 1
) r ON true
WHERE a.deleted_at IS NULL AND r.status = 'applied'
ORDER BY a.id;

-- name: LastPhase :one
SELECT id, phase, message, at FROM revision_events
WHERE app_id = @app_id AND revision = @revision
ORDER BY id DESC LIMIT 1;

-- name: InsertPhase :one
INSERT INTO revision_events (app_id, revision, phase, message)
VALUES (@app_id, @revision, @phase, @message)
RETURNING id, at;

-- name: ListPhases :many
SELECT id, phase, message, at FROM revision_events
WHERE app_id = @app_id AND revision = @revision
ORDER BY id
LIMIT 100;

-- name: TryFollowerLock :one
-- Session-level advisory lock: only one deploy-api replica runs the status follower.
SELECT pg_try_advisory_lock(sqlc.arg(lock_key)::bigint) AS locked;

-- name: FollowerUnlock :exec
SELECT pg_advisory_unlock(sqlc.arg(lock_key)::bigint);

-- name: HasPhase :one
SELECT EXISTS (
    SELECT 1 FROM revision_events WHERE app_id = @app_id AND revision = @revision AND phase = @phase
) AS seen;
