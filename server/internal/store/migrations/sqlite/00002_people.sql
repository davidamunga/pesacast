-- +goose Up
CREATE TABLE people (
  id            TEXT PRIMARY KEY,
  name          TEXT NOT NULL,
  email         TEXT NOT NULL UNIQUE, -- lower-cased in Go
  password_hash TEXT NOT NULL,
  role          TEXT NOT NULL,
  created_at    INTEGER NOT NULL
) STRICT;

CREATE TABLE sessions (
  token_hash   TEXT PRIMARY KEY,
  id           TEXT NOT NULL UNIQUE, -- to name it without the token
  device       TEXT NOT NULL,        -- like "Chrome on Mac"
  person_id    TEXT NOT NULL REFERENCES people (id),
  created_at   INTEGER NOT NULL,
  last_used_at INTEGER NOT NULL -- to the hour
) STRICT;
CREATE INDEX sessions_person ON sessions (person_id);

-- Links that work once: to set up the server, or to set a new password.
CREATE TABLE links (
  code_hash  TEXT PRIMARY KEY,
  kind       TEXT NOT NULL,
  person_id  TEXT REFERENCES people (id), -- whose password; none for setup
  ends_at    INTEGER NOT NULL
) STRICT;
