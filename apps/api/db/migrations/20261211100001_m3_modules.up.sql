-- M3: modules. A reusable set of questions of one type. A module used by a
-- published test is locked (locked_at) and refuses edits; recruiters copy it
-- to change it. Archived modules are hidden from the library.
CREATE TABLE modules (
  id             uuid PRIMARY KEY DEFAULT uuidv7(),
  company_id     uuid NOT NULL REFERENCES companies (id) ON DELETE CASCADE,
  type           text NOT NULL CHECK (type IN ('mcq', 'programming')),
  name           text NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
  complexity     text NOT NULL DEFAULT 'easy' CHECK (complexity IN ('easy', 'medium', 'complex')),
  total_time_sec integer NOT NULL DEFAULT 1800 CHECK (total_time_sec BETWEEN 60 AND 86400),
  tags           text[] NOT NULL DEFAULT '{}' CHECK (cardinality(tags) <= 20),
  intro          text NOT NULL DEFAULT '' CHECK (length(intro) <= 20000),
  -- shuffle_questions, shuffle_options, points {correct, wrong, blank}
  settings       jsonb NOT NULL DEFAULT '{}',
  copied_from    uuid REFERENCES modules (id) ON DELETE SET NULL,
  created_by     uuid REFERENCES users (id) ON DELETE SET NULL,
  locked_at      timestamptz,
  archived_at    timestamptz,
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now(),
  -- Lets questions reference (company_id, module_id), so a question can never
  -- belong to another company's module.
  UNIQUE (company_id, id)
);

-- List queries filter on company and archive state and page by id (UUID v7).
CREATE INDEX modules_company_id_idx ON modules (company_id, id DESC) WHERE archived_at IS NULL;
CREATE INDEX modules_tags_idx ON modules USING gin (tags);

CREATE TRIGGER set_updated_at BEFORE UPDATE ON modules
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();
