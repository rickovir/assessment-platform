-- M5: idempotency_keys. A candidate write with an Idempotency-Key header
-- stores its successful response here; a retry with the same key gets the
-- stored response instead of writing again (a replayed autosave, a Run sent
-- twice by a flaky network).
CREATE TABLE idempotency_keys (
  company_id  uuid NOT NULL,
  attempt_id  uuid NOT NULL,
  key         text NOT NULL CHECK (length(key) BETWEEN 1 AND 200),
  status_code integer NOT NULL,
  body        jsonb NOT NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (attempt_id, key),
  FOREIGN KEY (company_id, attempt_id) REFERENCES attempts (company_id, id) ON DELETE CASCADE
);
