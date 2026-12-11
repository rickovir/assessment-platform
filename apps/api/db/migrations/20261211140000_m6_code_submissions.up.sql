-- M6: code_submissions. One row per Run or Submit of a programming answer.
-- M5 owns answers; answer_id has no foreign key because answers is created
-- by M5's later migration (M6 adds the key once it exists; see the M6 page).
-- question_id is stored so M6 can grade without asking M5.
--   kind:   run (sample cases, or one custom input) | submit (every case)
--   status: queued -> running -> graded | error
-- revision goes up on every re-grade; a grade_submission job only records
-- its result when the revision it ran is still current. score and
-- max_score are set when graded (max_score = the question's max at the time).
CREATE TABLE code_submissions (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  company_id   uuid NOT NULL REFERENCES companies (id) ON DELETE CASCADE,
  answer_id    uuid NOT NULL,
  question_id  uuid NOT NULL REFERENCES questions (id) ON DELETE CASCADE,
  language_id  integer NOT NULL REFERENCES languages (id),
  kind         text NOT NULL CHECK (kind IN ('run', 'submit')),
  source       text NOT NULL CHECK (length(source) BETWEEN 1 AND 65536),
  custom_stdin text CHECK (custom_stdin IS NULL OR (kind = 'run' AND length(custom_stdin) <= 262144)),
  status       text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'graded', 'error')),
  score        numeric(8, 2),
  max_score    numeric(8, 2),
  error        text,
  batch_id     text,
  revision     integer NOT NULL DEFAULT 1,
  graded_at    timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, id)
);

CREATE INDEX code_submissions_answer_id_idx ON code_submissions (answer_id, created_at DESC);
CREATE INDEX code_submissions_company_id_idx ON code_submissions (company_id);

CREATE TRIGGER set_updated_at BEFORE UPDATE ON code_submissions
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();
