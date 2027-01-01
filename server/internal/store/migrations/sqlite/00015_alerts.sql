-- +goose Up
-- Who an alert can send to (ADR-0050).
CREATE TABLE recipients (
  id          TEXT PRIMARY KEY,
  business_id TEXT NOT NULL REFERENCES businesses (id),
  kind        TEXT NOT NULL, -- email or sms
  name        TEXT NOT NULL,
  address     TEXT NOT NULL, -- or a phone number, with its country
  tested_at   INTEGER,       -- when a provider last took a message for them
  created_at  INTEGER NOT NULL,
  UNIQUE (business_id, id),
  UNIQUE (business_id, kind, address)
) STRICT;

CREATE TABLE alerts (
  id          TEXT PRIMARY KEY,
  business_id TEXT NOT NULL REFERENCES businesses (id),
  name        TEXT NOT NULL,
  way         TEXT NOT NULL,    -- in or out
  account     TEXT NOT NULL,    -- only this one, or empty
  number_id   TEXT,             -- only this one
  lowest      INTEGER,          -- in cents
  highest     INTEGER,
  word        TEXT NOT NULL,    -- in the other person's name, or empty
  from_hour   INTEGER NOT NULL, -- in Kenya. The same as to_hour for the whole day
  to_hour     INTEGER NOT NULL,
  sms_limit   INTEGER NOT NULL, -- in a day
  paused      TEXT NOT NULL,    -- why it is off, or empty
  on_since    INTEGER NOT NULL, -- it is not for payments from before
  created_at  INTEGER NOT NULL,
  UNIQUE (business_id, id),
  FOREIGN KEY (business_id, number_id) REFERENCES numbers (business_id, id)
) STRICT;

CREATE TABLE alert_actions (
  business_id  TEXT NOT NULL,
  alert_id      TEXT NOT NULL,
  recipient_id TEXT NOT NULL,
  position     INTEGER NOT NULL,
  text         TEXT NOT NULL,
  PRIMARY KEY (alert_id, recipient_id),
  FOREIGN KEY (business_id, alert_id) REFERENCES alerts (business_id, id),
  FOREIGN KEY (business_id, recipient_id) REFERENCES recipients (business_id, id)
) STRICT;

-- Payments that no alert has looked at yet. Written together with the payment.
CREATE TABLE alert_notes (
  payment_id  TEXT PRIMARY KEY,
  business_id TEXT NOT NULL,
  arrived_at  INTEGER NOT NULL,
  FOREIGN KEY (business_id, payment_id) REFERENCES payments (business_id, id)
) STRICT;

-- What alerts sent or did not send. Also the queue.
CREATE TABLE alert_messages (
  id             TEXT PRIMARY KEY,
  business_id    TEXT NOT NULL,
  alert_id        TEXT NOT NULL,
  payment_id     TEXT NOT NULL,
  recipient_id   TEXT NOT NULL, -- may be gone
  recipient_name TEXT NOT NULL, -- as it was then
  kind           TEXT NOT NULL,
  address        TEXT NOT NULL, -- empty when it is done, like the text
  text           TEXT NOT NULL,
  parts          INTEGER NOT NULL,            -- that an SMS is charged as
  state          TEXT NOT NULL,               -- waiting, sending, sent, unsure or failed
  problem        TEXT NOT NULL DEFAULT '',
  status         INTEGER NOT NULL DEFAULT 0,
  tries          INTEGER NOT NULL DEFAULT 0,
  day            TEXT NOT NULL DEFAULT '',    -- in Kenya, that it counts for
  next_at        INTEGER NOT NULL,
  ends_at        INTEGER NOT NULL,            -- too late from then on
  made_at        INTEGER NOT NULL,
  tried_at       INTEGER,
  UNIQUE (alert_id, payment_id, recipient_id), -- never two for one payment
  FOREIGN KEY (business_id, alert_id) REFERENCES alerts (business_id, id),
  FOREIGN KEY (business_id, payment_id) REFERENCES payments (business_id, id)
) STRICT;
CREATE INDEX alert_messages_queue ON alert_messages (state, kind, next_at);
CREATE INDEX alert_messages_alert ON alert_messages (alert_id, made_at);
CREATE INDEX alert_messages_payment ON alert_messages (payment_id);
