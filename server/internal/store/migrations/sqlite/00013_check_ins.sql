-- +goose Up
-- What a phone said about itself when it last checked in (ADR-0045). Empty for one that never did.
ALTER TABLE senders ADD COLUMN checked_in_at INTEGER;
ALTER TABLE senders ADD COLUMN battery INTEGER; -- percent, if it knew
ALTER TABLE senders ADD COLUMN charging INTEGER;
ALTER TABLE senders ADD COLUMN reads_messages INTEGER;
ALTER TABLE senders ADD COLUMN unsent INTEGER; -- payments that wait on the phone
ALTER TABLE senders ADD COLUMN app_version TEXT;
