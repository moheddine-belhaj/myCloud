-- +goose Up

-- Usernames (M7): the owner part of tenant names, t-<username>-<app> and
-- <app>-<username>.mohedine.dev. Same format as deployspec.CheckUser; reserved
-- names (admin, dev, prod, ...) are refused in Go. NULL for accounts created
-- before M7 until an admin sets it with the CLI (set-username). A username never
-- changes once set: the user's tenants are named after it.
ALTER TABLE users ADD COLUMN username text;
ALTER TABLE users ADD CONSTRAINT users_username_format CHECK (username ~ '^[a-z][a-z0-9]{2,19}$');
CREATE UNIQUE INDEX users_username_key ON users (username);

-- +goose Down
DROP INDEX users_username_key;
ALTER TABLE users DROP CONSTRAINT users_username_format;
ALTER TABLE users DROP COLUMN username;
