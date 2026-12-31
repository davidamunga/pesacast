-- +goose Up
-- Who sends our email and SMS, at most one of each (ADR-0048).
CREATE TABLE providers (
  kind            TEXT PRIMARY KEY, -- email or sms
  adapter         TEXT NOT NULL,    -- which code of ours talks to it, like smtp
  sealed_settings TEXT NOT NULL,    -- with the key file, because a password or key is among them
  daily_limit     INTEGER NOT NULL, -- 0 for none
  paused          TEXT NOT NULL DEFAULT '',
  tested_at       INTEGER NOT NULL,
  problem         TEXT NOT NULL DEFAULT '', -- of the last test
  status          INTEGER NOT NULL DEFAULT 0
) STRICT;
-- How many messages went out on a day in Kenya.
CREATE TABLE messages_sent (
  kind TEXT NOT NULL,
  day  TEXT NOT NULL,
  sent INTEGER NOT NULL,
  PRIMARY KEY (kind, day)
) STRICT;
-- The name that SMS of this business come from. Empty for the one in the settings.
ALTER TABLE businesses ADD COLUMN sms_sender TEXT NOT NULL DEFAULT '';
