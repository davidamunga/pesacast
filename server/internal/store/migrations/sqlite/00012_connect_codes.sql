-- +goose Up
-- One-time codes that a phone changes for its token and secret (ADR-0044).
CREATE TABLE connect_codes (
  code_hash    TEXT PRIMARY KEY,
  business_id  TEXT NOT NULL,
  sender_id    TEXT NOT NULL,
  sealed_token TEXT NOT NULL, -- with the key file. The sender itself keeps only a hash
  claim_hash   TEXT,          -- of the phone that used it, which may ask again
  ends_at      INTEGER NOT NULL,
  FOREIGN KEY (business_id, sender_id) REFERENCES senders (business_id, id)
) STRICT;
