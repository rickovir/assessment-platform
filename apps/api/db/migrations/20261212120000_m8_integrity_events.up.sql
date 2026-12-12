-- M8: integrity_events. Signals recorded in the candidate's browser during
-- an attempt (FR-17), shown to recruiters by M7 through integrity.Timeline.
-- They never fail anyone on their own.
--   type: tab_hidden (the page was hidden: another tab, minimised),
--         window_blur (the window lost focus while the page stayed visible),
--         paste (text pasted into the runner; paste_length characters, the
--         text itself is never sent)
-- client_event_id is minted in the browser; a batch retried after a lost
-- connection is not stored twice (UNIQUE (attempt_id, client_event_id)).
-- occurred_at is the browser's time, clamped by the server to the attempt's
-- start and end; received_at is the server's.
-- The composite foreign key keeps an event in its attempt's company.
CREATE TABLE integrity_events (
  id              uuid PRIMARY KEY DEFAULT uuidv7(),
  company_id      uuid NOT NULL REFERENCES companies (id) ON DELETE CASCADE,
  attempt_id      uuid NOT NULL,
  client_event_id uuid NOT NULL,
  type            text NOT NULL CHECK (type IN ('tab_hidden', 'window_blur', 'paste')),
  occurred_at     timestamptz NOT NULL,
  question_id     uuid,
  paste_length    integer CHECK (paste_length >= 0),
  received_at     timestamptz NOT NULL DEFAULT now(),
  UNIQUE (attempt_id, client_event_id),
  CHECK ((type = 'paste') = (paste_length IS NOT NULL)),
  FOREIGN KEY (company_id, attempt_id) REFERENCES attempts (company_id, id) ON DELETE CASCADE
);

CREATE INDEX integrity_events_attempt_idx ON integrity_events (company_id, attempt_id, occurred_at);
