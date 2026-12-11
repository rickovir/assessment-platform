-- M4: tests. A test is a set of modules with a deadline that candidates are
-- invited to. status is draft until published, then open; "closed" is never
-- stored: it is an open test whose deadline_at has passed (FR-07).
CREATE TABLE tests (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  company_id   uuid NOT NULL REFERENCES companies (id) ON DELETE CASCADE,
  name         text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
  intro        text NOT NULL DEFAULT '' CHECK (length(intro) <= 20000),
  deadline_at  timestamptz NOT NULL,
  sequential   boolean NOT NULL DEFAULT false,
  status       text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'open')),
  published_at timestamptz,
  created_by   uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  CHECK ((status = 'open') = (published_at IS NOT NULL)),
  -- Lets test_modules and invitations reference (company_id, test_id).
  UNIQUE (company_id, id)
);

-- Lists filter on company and page by id (UUID v7, newest first).
CREATE INDEX tests_company_id_idx ON tests (company_id, id DESC);

CREATE TRIGGER set_updated_at BEFORE UPDATE ON tests
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();
