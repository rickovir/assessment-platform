-- M4: test_modules. The modules of a test in order, each with its own time
-- limit, passing grade (percent of the module's max points) and the
-- languages a candidate may use (languages.id; empty for multiple choice).
-- module_id points at M3's modules through (company_id, id), so a test can
-- never use another company's module. Modules are archived, never deleted.
CREATE TABLE test_modules (
  id                   uuid PRIMARY KEY DEFAULT uuidv7(),
  company_id           uuid NOT NULL,
  test_id              uuid NOT NULL,
  module_id            uuid NOT NULL,
  position             integer NOT NULL CHECK (position >= 0),
  time_limit_sec       integer NOT NULL CHECK (time_limit_sec BETWEEN 60 AND 86400),
  passing_grade        numeric(5, 2) NOT NULL DEFAULT 50 CHECK (passing_grade BETWEEN 0 AND 100),
  allowed_language_ids integer[] NOT NULL DEFAULT '{}',
  FOREIGN KEY (company_id, test_id) REFERENCES tests (company_id, id) ON DELETE CASCADE,
  FOREIGN KEY (company_id, module_id) REFERENCES modules (company_id, id),
  UNIQUE (test_id, position),
  UNIQUE (test_id, module_id)
);

CREATE INDEX test_modules_module_id_idx ON test_modules (module_id);
