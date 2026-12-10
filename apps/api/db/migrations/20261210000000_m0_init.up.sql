-- M0 Foundation: shared database objects every module may use.
-- Module tables arrive in their own migrations (m1_..., m3_..., and so on).
-- Primary keys use Postgres 18's built-in uuidv7(), which sorts by creation time:
--   id uuid PRIMARY KEY DEFAULT uuidv7()

-- Case-insensitive text for emails (users.email, candidates.email).
CREATE EXTENSION IF NOT EXISTS citext;

-- Keeps an updated_at column current. Attach per table:
--   CREATE TRIGGER set_updated_at BEFORE UPDATE ON <table>
--     FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  NEW.updated_at := now();
  RETURN NEW;
END;
$$;
