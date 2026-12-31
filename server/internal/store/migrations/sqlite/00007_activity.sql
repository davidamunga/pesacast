-- +goose Up
-- Who did what, and when (ADR-0038). Names are kept as they were, because what they belong to can be
-- renamed or removed. For the same reason nothing here refers to another table.
CREATE TABLE activity (
  id          TEXT PRIMARY KEY,
  at          INTEGER NOT NULL,
  action      TEXT NOT NULL,
  person_id   TEXT, -- empty for a command on the server, and for someone who could not sign in
  person_name TEXT NOT NULL,
  business_id TEXT, -- if it is about one
  item_id     TEXT NOT NULL,
  item_name   TEXT NOT NULL,
  detail      TEXT NOT NULL,
  changes     TEXT NOT NULL, -- words from a fixed list, with spaces between them
  times       INTEGER NOT NULL, -- wrong passwords within an hour are one row
  last_at     INTEGER NOT NULL -- the last of those times
) STRICT;
CREATE INDEX activity_at ON activity (at, id);
