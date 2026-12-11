-- M5: attempts. One per invitation, created when the candidate first opens
-- their link (the invitation then moves to started through M4's
-- InvitationProgress). test_id is copied from the invitation so M7 can list
-- a test's attempts without joining M4's tables.
--   status: in_progress -> finished
--   finish_reason: candidate (pressed Finish), all_submitted (last module
--   submitted), deadline (the test's deadline passed; finalize_attempt)
-- total_* are set when the attempt finishes and updated by re-grades
-- (M6's ScoreRecorder): earned and possible points, the percentage and pass.
CREATE TABLE attempts (
  id             uuid PRIMARY KEY DEFAULT uuidv7(),
  company_id     uuid NOT NULL REFERENCES companies (id) ON DELETE CASCADE,
  invitation_id  uuid NOT NULL UNIQUE REFERENCES invitations (id) ON DELETE CASCADE,
  test_id        uuid NOT NULL REFERENCES tests (id) ON DELETE CASCADE,
  status         text NOT NULL DEFAULT 'in_progress' CHECK (status IN ('in_progress', 'finished')),
  started_at     timestamptz NOT NULL DEFAULT now(),
  finished_at    timestamptz,
  finish_reason  text CHECK (finish_reason IN ('candidate', 'all_submitted', 'deadline')),
  total_earned   numeric(8, 2),
  total_possible numeric(8, 2),
  total_score    numeric(8, 2),
  passed         boolean,
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, id),
  CHECK ((status = 'finished') = (finished_at IS NOT NULL))
);

CREATE INDEX attempts_test_id_idx ON attempts (company_id, test_id);

CREATE TRIGGER set_updated_at BEFORE UPDATE ON attempts
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();
