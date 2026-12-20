-- +goose Up

-- url: the public address the deployer answered for an applied revision (empty if the app isn't
-- public or the revision wasn't applied). Stored because only the deployer knows its environment:
-- in dev the host is <app>-<user>-dev.mohedine.dev, in prod <app>-<user>.mohedine.dev.
ALTER TABLE revisions ADD COLUMN url text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE revisions DROP COLUMN url;
