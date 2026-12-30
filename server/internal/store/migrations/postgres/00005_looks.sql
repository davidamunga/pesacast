-- +goose Up
-- How a business looks in the admin. No color means PesaCast's own.
ALTER TABLE businesses ADD COLUMN color TEXT NOT NULL DEFAULT '';

CREATE TABLE logos (
  business_id TEXT PRIMARY KEY REFERENCES businesses (id),
  version     TEXT NOT NULL, -- changes with the picture, so that browsers can keep it
  png         BYTEA NOT NULL
);
