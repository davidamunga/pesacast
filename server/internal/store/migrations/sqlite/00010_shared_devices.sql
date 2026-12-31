-- +goose Up
-- When a sign-in on a shared device ends, however much it is used (ADR-0041). NULL for the others.
ALTER TABLE sessions ADD COLUMN ends_at INTEGER;
