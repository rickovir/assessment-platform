-- M5: module_attempts. One per test module per attempt; holds the
-- server-side timer (FR-10). deadline_at = least(started_at + the module's
-- time limit, the test's deadline); answers are accepted until deadline_at
-- plus 5 s grace, then the module is submitted automatically.
-- question_order is the order the candidate sees (shuffled when the module
-- says so), fixed at start so a refresh shows the same order.
--   submit_reason: candidate | time_up | test_finished (open when the
--   attempt finished) | not_started (never opened; started_at is null)
-- earned / max_score are points, score the percentage (M6's ScoreModule).
CREATE TABLE module_attempts (
  id             uuid PRIMARY KEY DEFAULT uuidv7(),
  company_id     uuid NOT NULL,
  attempt_id     uuid NOT NULL,
  test_module_id uuid NOT NULL REFERENCES test_modules (id) ON DELETE CASCADE,
  started_at     timestamptz,
  deadline_at    timestamptz,
  submitted_at   timestamptz,
  submit_reason  text CHECK (submit_reason IN ('candidate', 'time_up', 'test_finished', 'not_started')),
  question_order uuid[] NOT NULL DEFAULT '{}',
  earned         numeric(8, 2),
  max_score      numeric(8, 2),
  score          numeric(8, 2),
  passed         boolean,
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (company_id, attempt_id) REFERENCES attempts (company_id, id) ON DELETE CASCADE,
  UNIQUE (attempt_id, test_module_id),
  UNIQUE (company_id, id),
  CHECK ((started_at IS NULL) = (deadline_at IS NULL)),
  CHECK ((submitted_at IS NULL) = (submit_reason IS NULL)),
  CHECK (started_at IS NOT NULL OR submit_reason = 'not_started')
);

CREATE TRIGGER set_updated_at BEFORE UPDATE ON module_attempts
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();
