-- M7: attempt_reviews. A recruiter's rating (1 to 5) and notes on one
-- attempt (FR-22). One row per attempt, created on the first save and
-- updated after; M5's attempts row is never written by M7.
-- The composite foreign key keeps a review in its attempt's company.
CREATE TABLE attempt_reviews (
  attempt_id  uuid PRIMARY KEY,
  company_id  uuid NOT NULL REFERENCES companies (id) ON DELETE CASCADE,
  rating      smallint CHECK (rating BETWEEN 1 AND 5),
  notes       text NOT NULL DEFAULT '' CHECK (char_length(notes) <= 10000),
  reviewed_by uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (company_id, attempt_id) REFERENCES attempts (company_id, id) ON DELETE CASCADE
);

CREATE INDEX attempt_reviews_company_idx ON attempt_reviews (company_id);

CREATE TRIGGER set_updated_at BEFORE UPDATE ON attempt_reviews
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();
