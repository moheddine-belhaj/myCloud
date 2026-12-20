-- name: CreateUser :one
INSERT INTO users (email, username, password_hash, role)
VALUES (@email, @username, @password_hash, @role)
RETURNING id, email, username, role, created_at;

-- name: GetUserByEmail :one
SELECT id, email, password_hash, role, created_at, username
FROM users
WHERE email = @email;

-- name: GetUserByID :one
SELECT id, email, username, role, created_at
FROM users
WHERE id = @id;

-- name: SetUsername :one
-- Sets the username of an account that has none yet (accounts from before M7).
-- No row: unknown email, or the account already has a username.
UPDATE users
SET username = @username
WHERE email = @email
  AND username IS NULL
RETURNING id, email, username, role, created_at;

-- name: GetPasswordHash :one
SELECT password_hash
FROM users
WHERE id = @id;