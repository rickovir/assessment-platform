-- M3: questions. One row per question of a module. company_id is copied
-- from the module so every query can filter on it directly.
--
-- Programming questions carry their limits and compare mode as columns (M2
-- reads them through QuestionReader.GradingView):
--   cpu_time_ms, memory_kb  NULL = M2's defaults (2,000 ms, 64 MB)
--   compare_mode            trimmed (default) or exact
-- Verification (FR-05): verify_status is unverified until the reference
-- solution passes every test case. Any change to the cases, the reference
-- solution, the limits or the compare mode bumps revision and resets it; a
-- verify job only records its result when the revision it ran is current.
CREATE TABLE questions (
  id                    uuid PRIMARY KEY DEFAULT uuidv7(),
  company_id            uuid NOT NULL REFERENCES companies (id) ON DELETE CASCADE,
  module_id             uuid NOT NULL,
  position              integer NOT NULL CHECK (position >= 0),
  body                  text NOT NULL DEFAULT '' CHECK (length(body) <= 50000),
  image_url             text CHECK (image_url IS NULL OR length(image_url) <= 2000),
  max_score             numeric(8, 2) NOT NULL DEFAULT 1 CHECK (max_score >= 0),
  explanation           text NOT NULL DEFAULT '' CHECK (length(explanation) <= 20000),
  -- Programming: {"starter_code": {"<language slug>": "<source>"}}
  config                jsonb NOT NULL DEFAULT '{}',
  reference_source      text NOT NULL DEFAULT '' CHECK (length(reference_source) <= 65536),
  reference_language_id integer REFERENCES languages (id),
  compare_mode          text NOT NULL DEFAULT 'trimmed' CHECK (compare_mode IN ('trimmed', 'exact')),
  cpu_time_ms           integer CHECK (cpu_time_ms BETWEEN 100 AND 15000),
  memory_kb             integer CHECK (memory_kb BETWEEN 2048 AND 524288),
  revision              integer NOT NULL DEFAULT 1,
  verify_status         text NOT NULL DEFAULT 'unverified'
                          CHECK (verify_status IN ('unverified', 'pending', 'passed', 'failed', 'error')),
  verify_result         jsonb,
  verified_at           timestamptz,
  created_at            timestamptz NOT NULL DEFAULT now(),
  updated_at            timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (company_id, module_id) REFERENCES modules (company_id, id) ON DELETE CASCADE
);

CREATE INDEX questions_module_id_idx ON questions (module_id, position);
CREATE INDEX questions_company_id_idx ON questions (company_id);

CREATE TRIGGER set_updated_at BEFORE UPDATE ON questions
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();
