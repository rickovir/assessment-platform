-- M6: code_case_results. One row per test case of a graded run or submit,
-- in run order. The case is copied (position, is_sample, weight) rather
-- than referenced: M3 replaces test cases with new IDs when they change,
-- and a re-grade replaces these rows. test_case_id is NULL for a custom
-- input run. stdout, stderr and compile_output are cut to 4 KB by M2.
--   status: accepted, wrong_answer, time_limit_exceeded, runtime_error,
--           compilation_error, or ran (custom input: no expected output)
CREATE TABLE code_case_results (
  id             uuid PRIMARY KEY DEFAULT uuidv7(),
  company_id     uuid NOT NULL,
  submission_id  uuid NOT NULL,
  test_case_id   uuid,
  position       integer NOT NULL CHECK (position >= 0),
  is_sample      boolean NOT NULL,
  weight         numeric(8, 2) NOT NULL,
  judge0_token   text NOT NULL DEFAULT '',
  status         text NOT NULL CHECK (status IN ('accepted', 'wrong_answer', 'time_limit_exceeded',
                   'runtime_error', 'compilation_error', 'ran')),
  time_ms        integer NOT NULL DEFAULT 0,
  memory_kb      integer NOT NULL DEFAULT 0,
  stdout         text NOT NULL DEFAULT '',
  stderr         text NOT NULL DEFAULT '',
  compile_output text NOT NULL DEFAULT '',
  message        text NOT NULL DEFAULT '',
  truncated      boolean NOT NULL DEFAULT false,
  FOREIGN KEY (company_id, submission_id) REFERENCES code_submissions (company_id, id) ON DELETE CASCADE,
  UNIQUE (submission_id, position)
);
