-- +goose Up
-- Links that let someone make an account (ADR-0040). The role and businesses are what they will get.
CREATE TABLE invites (
  id        TEXT PRIMARY KEY,
  code_hash TEXT NOT NULL UNIQUE,
  name      TEXT NOT NULL, -- who it is for
  role      TEXT NOT NULL,
  shares    TEXT NOT NULL, -- JSON: each business, and every number or which ones
  made_by   TEXT NOT NULL, -- a person. The link ends when they stop being an owner
  ends_at   INTEGER NOT NULL
) STRICT;

ALTER TABLE links ADD COLUMN made_by TEXT NOT NULL DEFAULT '';

-- Who was shown a phone's token and secret. Empty for a command on the server, and before this.
ALTER TABLE senders ADD COLUMN added_by TEXT NOT NULL DEFAULT '';
