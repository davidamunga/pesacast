-- +goose Up
-- A till and the person's own M-PESA are two accounts, and one phone can get messages about both
-- (ADR-0036). Whatever is here already is from before tills could be read.
ALTER TABLE payments ADD COLUMN account TEXT NOT NULL DEFAULT 'mpesa';

-- Which account's payments a key or webhook gets. Empty for both.
ALTER TABLE subscribers ADD COLUMN account TEXT NOT NULL DEFAULT '';
