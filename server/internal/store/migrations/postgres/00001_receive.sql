-- +goose Up
CREATE TABLE settings (
  name  TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

CREATE TABLE businesses (
  id         TEXT PRIMARY KEY,
  name       TEXT NOT NULL,
  last_seq   BIGINT NOT NULL DEFAULT 0, -- the seq of its newest payment
  created_at BIGINT NOT NULL
);

-- Keys that include business_id make the database refuse a row that mixes two businesses.
CREATE TABLE numbers (
  id          TEXT PRIMARY KEY,
  business_id TEXT NOT NULL REFERENCES businesses (id),
  name        TEXT NOT NULL,
  phone       TEXT NOT NULL,
  paused_at   BIGINT,
  removed_at  BIGINT, -- kept, so past payments keep their label
  created_at  BIGINT NOT NULL,
  UNIQUE (business_id, id)
);

CREATE TABLE senders (
  id            TEXT PRIMARY KEY,
  business_id   TEXT NOT NULL,
  number_id     TEXT NOT NULL,
  token_hash    TEXT NOT NULL UNIQUE,
  sealed_secret TEXT NOT NULL,
  must_sign     BOOLEAN NOT NULL, -- set for good by its first valid signature
  last_heard_at BIGINT,
  revoked_at    BIGINT,
  created_at    BIGINT NOT NULL,
  UNIQUE (business_id, id),
  FOREIGN KEY (business_id, number_id) REFERENCES numbers (business_id, id)
);
CREATE INDEX senders_number ON senders (number_id);

CREATE TABLE raw_events (
  id          TEXT PRIMARY KEY,
  business_id TEXT NOT NULL,
  sender_id   TEXT NOT NULL,
  received_at BIGINT NOT NULL,
  body        BYTEA NOT NULL,
  problem     TEXT, -- why it could not be read in full, if so
  FOREIGN KEY (business_id, sender_id) REFERENCES senders (business_id, id)
);
CREATE INDEX raw_events_received ON raw_events (received_at);

-- Money is whole cents and time is UTC milliseconds.
CREATE TABLE payments (
  id          TEXT PRIMARY KEY,
  business_id TEXT NOT NULL,
  number_id   TEXT NOT NULL,
  seq         BIGINT NOT NULL,
  ref         TEXT NOT NULL,
  time        BIGINT NOT NULL,
  direction   TEXT NOT NULL,
  type        TEXT NOT NULL,
  currency    TEXT NOT NULL,
  amount      BIGINT NOT NULL,
  party       TEXT NOT NULL,
  balance     BIGINT,
  cost        BIGINT,
  search      TEXT NOT NULL, -- lower-cased in Go: the two databases disagree about accents
  created_at  BIGINT NOT NULL,
  UNIQUE (business_id, ref, time, direction),
  UNIQUE (business_id, seq),
  UNIQUE (business_id, id),
  FOREIGN KEY (business_id, number_id) REFERENCES numbers (business_id, id)
);
CREATE INDEX payments_time ON payments (business_id, time);

CREATE TABLE payment_sources (
  business_id TEXT NOT NULL,
  payment_id  TEXT NOT NULL,
  sender_id   TEXT NOT NULL,
  received_at BIGINT NOT NULL,
  PRIMARY KEY (payment_id, sender_id),
  FOREIGN KEY (business_id, payment_id) REFERENCES payments (business_id, id),
  FOREIGN KEY (business_id, sender_id) REFERENCES senders (business_id, id)
);
