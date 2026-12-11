-- M4: invitations. One per candidate per test. The link's token is never
-- stored: token_hash is its SHA-256 (looked up by M5's InvitationResolver)
-- and token_salt the random input the server signs with INVITATION_KEY to
-- rebuild the link for copy and resend.
--   status: pending (email queued) -> sent -> started -> completed
--   started and completed are recorded by M5 through InvitationProgress.
CREATE TABLE invitations (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  company_id   uuid NOT NULL,
  test_id      uuid NOT NULL,
  candidate_id uuid NOT NULL,
  token_hash   bytea NOT NULL UNIQUE CHECK (length(token_hash) = 32),
  token_salt   bytea NOT NULL CHECK (length(token_salt) = 16),
  status       text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'started', 'completed')),
  sent_at      timestamptz,
  send_count   integer NOT NULL DEFAULT 0,
  last_error   text,
  started_at   timestamptz,
  completed_at timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (company_id, test_id) REFERENCES tests (company_id, id) ON DELETE CASCADE,
  FOREIGN KEY (company_id, candidate_id) REFERENCES candidates (company_id, id) ON DELETE CASCADE,
  UNIQUE (test_id, candidate_id)
);

CREATE INDEX invitations_test_id_status_idx ON invitations (test_id, status);

CREATE TRIGGER set_updated_at BEFORE UPDATE ON invitations
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();
