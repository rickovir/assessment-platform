-- M5: answers. One per question per module attempt, autosaved (FR-11).
--   response: {"option_id": uuid | null} for multiple choice,
--             {"language_id": int, "source": text} for programming.
-- The answer's Runs and Submits live in M6's code_submissions (answer_id);
-- the latest Submit counts. score is null until graded (multiple choice on
-- module submit, programming when M6's ScoreRecorder reports the submit).
CREATE TABLE answers (
  id                uuid PRIMARY KEY DEFAULT uuidv7(),
  company_id        uuid NOT NULL,
  module_attempt_id uuid NOT NULL,
  question_id       uuid NOT NULL REFERENCES questions (id) ON DELETE CASCADE,
  response          jsonb NOT NULL DEFAULT '{}',
  score             numeric(8, 2),
  time_spent_sec    integer NOT NULL DEFAULT 0 CHECK (time_spent_sec >= 0),
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (company_id, module_attempt_id) REFERENCES module_attempts (company_id, id) ON DELETE CASCADE,
  UNIQUE (module_attempt_id, question_id)
);

CREATE TRIGGER set_updated_at BEFORE UPDATE ON answers
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();
