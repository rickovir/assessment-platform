-- M3: question_options. Options A to E of a multiple-choice question; at most
-- one is correct (the service requires exactly one before a module locks).
CREATE TABLE question_options (
  id          uuid PRIMARY KEY DEFAULT uuidv7(),
  question_id uuid NOT NULL REFERENCES questions (id) ON DELETE CASCADE,
  label       text NOT NULL CHECK (label IN ('A', 'B', 'C', 'D', 'E')),
  body        text NOT NULL CHECK (length(body) BETWEEN 1 AND 5000),
  is_correct  boolean NOT NULL DEFAULT false,
  UNIQUE (question_id, label)
);

CREATE UNIQUE INDEX question_options_one_correct_idx ON question_options (question_id) WHERE is_correct;
