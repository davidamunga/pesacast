-- +goose Up
-- Which businesses someone who is not an owner can see (ADR-0039). Owners see all, and have no rows here.
CREATE TABLE person_businesses (
  person_id    TEXT NOT NULL REFERENCES people (id),
  business_id  TEXT NOT NULL REFERENCES businesses (id),
  every_number INTEGER NOT NULL, -- also later ones. If not, only those in person_numbers
  PRIMARY KEY (person_id, business_id)
) STRICT;

CREATE TABLE person_numbers (
  person_id   TEXT NOT NULL,
  business_id TEXT NOT NULL,
  number_id   TEXT NOT NULL,
  PRIMARY KEY (person_id, number_id),
  FOREIGN KEY (person_id, business_id) REFERENCES person_businesses (person_id, business_id),
  FOREIGN KEY (business_id, number_id) REFERENCES numbers (business_id, id)
) STRICT;
