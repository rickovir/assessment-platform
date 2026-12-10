-- M1: users. Recruiters; each belongs to one company. Emails are unique across
-- all companies because sign-in takes only an email and a password.
CREATE TABLE users (
  id            uuid PRIMARY KEY DEFAULT uuidv7(),
  company_id    uuid NOT NULL REFERENCES companies (id) ON DELETE CASCADE,
  email         citext NOT NULL UNIQUE CHECK (length(email) BETWEEN 3 AND 254),
  password_hash text NOT NULL,
  name          text NOT NULL DEFAULT '' CHECK (length(name) <= 200),
  last_login_at timestamptz,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX users_company_id_idx ON users (company_id);

CREATE TRIGGER set_updated_at BEFORE UPDATE ON users
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();
