-- +goose Up
-- Set on a sender for a new phone until its first contact, when the number's other senders stop.
ALTER TABLE senders ADD COLUMN replaces BOOLEAN NOT NULL DEFAULT FALSE;
