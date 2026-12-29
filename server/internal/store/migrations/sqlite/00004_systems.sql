-- +goose Up
-- What a sender calls itself, to pass on to your systems with its payments.
ALTER TABLE senders ADD COLUMN source TEXT NOT NULL DEFAULT '';
ALTER TABLE senders ADD COLUMN device TEXT NOT NULL DEFAULT '';

-- Whoever gets a business's payments: a webhook, or a script with a key.
CREATE TABLE subscribers (
  id           TEXT PRIMARY KEY,
  business_id  TEXT NOT NULL REFERENCES businesses (id),
  kind         TEXT NOT NULL,    -- webhook or key
  name         TEXT NOT NULL,
  token_hash   TEXT UNIQUE,      -- of a key
  token_end    TEXT,             -- its last characters, to tell keys apart
  every_number INTEGER NOT NULL, -- if not, only those in subscriber_numbers
  money_out    INTEGER NOT NULL, -- if not, only money that came in
  balances     INTEGER NOT NULL,
  last_used_at INTEGER,          -- of a key, to a few minutes
  created_at   INTEGER NOT NULL,
  UNIQUE (business_id, id)
) STRICT;
CREATE INDEX subscribers_business ON subscribers (business_id, kind);

CREATE TABLE subscriber_numbers (
  business_id   TEXT NOT NULL,
  subscriber_id TEXT NOT NULL,
  number_id     TEXT NOT NULL,
  PRIMARY KEY (subscriber_id, number_id),
  FOREIGN KEY (business_id, subscriber_id) REFERENCES subscribers (business_id, id),
  FOREIGN KEY (business_id, number_id) REFERENCES numbers (business_id, id)
) STRICT;

CREATE TABLE webhooks (
  id            TEXT PRIMARY KEY,
  business_id   TEXT NOT NULL,
  url           TEXT NOT NULL,
  sealed_secret TEXT NOT NULL,
  paused        TEXT NOT NULL,              -- why nothing is sent, or empty
  problem       TEXT NOT NULL DEFAULT '',   -- why the last try failed, or empty
  status        INTEGER NOT NULL DEFAULT 0, -- what the last try was answered, or 0
  tries         INTEGER NOT NULL DEFAULT 0, -- that failed in a row
  failing_since INTEGER,
  next_at       INTEGER NOT NULL DEFAULT 0,
  delivered_at  INTEGER,
  FOREIGN KEY (business_id, id) REFERENCES subscribers (business_id, id)
) STRICT;

-- This is the queue. A payment and its deliveries are written together.
CREATE TABLE deliveries (
  business_id TEXT NOT NULL,
  webhook_id  TEXT NOT NULL REFERENCES webhooks (id),
  payment_id  TEXT NOT NULL,
  seq         INTEGER NOT NULL,              -- the payment's, for the order
  state       TEXT NOT NULL,                 -- waiting, delivered or failed
  tries       INTEGER NOT NULL DEFAULT 0,
  status      INTEGER NOT NULL DEFAULT 0,
  problem     TEXT NOT NULL DEFAULT '',
  tried_at    INTEGER,
  PRIMARY KEY (webhook_id, payment_id),
  FOREIGN KEY (business_id, webhook_id) REFERENCES subscribers (business_id, id),
  FOREIGN KEY (business_id, payment_id) REFERENCES payments (business_id, id)
) STRICT;
CREATE INDEX deliveries_queue ON deliveries (webhook_id, state, seq);
CREATE INDEX deliveries_payment ON deliveries (payment_id);
