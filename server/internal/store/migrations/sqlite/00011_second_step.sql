-- +goose Up
-- What someone signs in with besides a password (ADR-0042).
CREATE TABLE two_step (
  person_id TEXT PRIMARY KEY REFERENCES people(id),
  secret    TEXT NOT NULL,    -- sealed with the key file
  last_step INTEGER NOT NULL, -- of the last code that was used, so that none works twice
  since     INTEGER NOT NULL
) STRICT;

-- Each is deleted when it is used. They are short, so a hash would not hide them.
CREATE TABLE recovery_codes (
  person_id TEXT NOT NULL REFERENCES people(id),
  code      TEXT NOT NULL, -- sealed with the key file
  PRIMARY KEY (person_id, code)
) STRICT;

CREATE TABLE passkeys (
  id            TEXT PRIMARY KEY,
  person_id     TEXT NOT NULL REFERENCES people(id),
  name          TEXT NOT NULL, -- the browser it was added in
  domain        TEXT NOT NULL, -- the only one it works at
  credential_id TEXT NOT NULL UNIQUE,
  credential    TEXT NOT NULL, -- JSON, from the webauthn package. Nothing in it is secret
  created_at    INTEGER NOT NULL,
  used_at       INTEGER
) STRICT;
CREATE INDEX passkeys_of ON passkeys (person_id);

-- Whether a sign-in used one of them. One that did not ends when it is needed.
ALTER TABLE sessions ADD COLUMN second INTEGER NOT NULL DEFAULT 0;
