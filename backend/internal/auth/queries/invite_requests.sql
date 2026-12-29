-- name: CreateInviteRequest :one
-- A new request from /register. Fails with a unique violation on
-- invite_requests_pending_email_key when this email already has an open one.
INSERT INTO invite_requests (full_name, email, username, project, description, stack, repo)
VALUES (@full_name, @email, @username, @project, @description, @stack, sqlc.narg(repo))
RETURNING id, created_at;

-- name: ListPendingInviteRequests :many
-- The admin's queue, oldest first.
SELECT id, full_name, email, username, project, description, stack, repo, created_at
FROM invite_requests
WHERE status = 'pending'
ORDER BY created_at;

-- name: AcceptInviteRequest :one
-- Marks a pending request as accepted and links the invite made for it. Returns
-- no row (pgx.ErrNoRows) when the request doesn't exist or is already decided.
-- Run it in the same transaction as CreateInvite.
UPDATE invite_requests
SET status = 'accepted', decided_at = now(), decided_by = sqlc.narg(decided_by), invite_id = @invite_id
WHERE id = @id AND status = 'pending'
RETURNING full_name, email, username;

-- name: DeclineInviteRequest :execrows
-- Marks a pending request as declined; 0 rows when it doesn't exist or is already decided.
UPDATE invite_requests
SET status = 'declined', decided_at = now(), decided_by = sqlc.narg(decided_by)
WHERE id = @id AND status = 'pending';

-- name: DeleteOldInviteRequests :execrows
-- Retention (Privacy Policy, section 4): accepted requests whose invite was used,
-- and every request decided (or left open) more than 180 days ago.
DELETE FROM invite_requests r
WHERE (r.status = 'accepted' AND EXISTS (
          SELECT 1 FROM invites i WHERE i.id = r.invite_id AND i.used_at IS NOT NULL))
   OR coalesce(r.decided_at, r.created_at) < now() - interval '180 days';

-- name: UsernameTaken :one
-- Whether an account already has this username (the request form says so early).
SELECT EXISTS (SELECT 1 FROM users WHERE username = @username);
