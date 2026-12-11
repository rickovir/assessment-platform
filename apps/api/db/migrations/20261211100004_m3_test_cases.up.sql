-- M3: test_cases. Stdin/stdout cases of a programming question. Sample cases
-- are shown to the candidate; hidden ones only report pass or fail. At most
-- 20 per question (one Judge0 batch, execution.MaxCases).
CREATE TABLE test_cases (
  id              uuid PRIMARY KEY DEFAULT uuidv7(),
  question_id     uuid NOT NULL REFERENCES questions (id) ON DELETE CASCADE,
  position        integer NOT NULL CHECK (position BETWEEN 0 AND 19),
  stdin           text NOT NULL DEFAULT '' CHECK (length(stdin) <= 1048576),
  expected_output text NOT NULL DEFAULT '' CHECK (length(expected_output) <= 1048576),
  weight          numeric(8, 2) NOT NULL DEFAULT 1 CHECK (weight > 0),
  is_sample       boolean NOT NULL DEFAULT false,
  UNIQUE (question_id, position)
);
