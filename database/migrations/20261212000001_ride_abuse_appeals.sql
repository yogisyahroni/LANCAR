-- RH-017 (paket 10) scope item 2: an appeal record for a REFER_TO_REVIEW decision.
--
-- The escalation rule (domain.EvaluateRideAbuseEscalation) is deliberate about
-- never deactivating an account on its own: it stops at REFER_TO_REVIEW and hands
-- the decision to a human. An appeal only means something if the decision it
-- contests has an identity and a recorded basis, so this migration adds both
-- halves:
--
--   ride_abuse_escalations — one row per decision actually taken, carrying the
--   count and window the rule used, so a reviewer can re-derive the outcome
--   rather than trusting a stored boolean.
--
--   ride_abuse_appeals — the subject's contest of one escalation, following the
--   same shape the enforcement appeals already use (reason, status, reviewed_by,
--   reviewed_at). Reusing that vocabulary keeps one admin-queue mental model.
--
-- Neither table can deactivate an account. There is no `deactivated` column and
-- no status that means "banned": restoration stays a separate, human, audited
-- action.
--
-- +goose Up
CREATE TABLE IF NOT EXISTS ride_abuse_escalations (
  id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  subject_id       UUID NOT NULL REFERENCES users(id),
  action           VARCHAR(20) NOT NULL CHECK (action IN ('WARN', 'REFER_TO_REVIEW')),
  cases_in_window  INTEGER NOT NULL CHECK (cases_in_window > 0),
  window_days      INTEGER NOT NULL CHECK (window_days > 0),
  -- The reason the rule produced, kept verbatim so the appeal is judged against
  -- the words the subject was actually shown.
  reason           TEXT NOT NULL,
  rule_version     VARCHAR(64) NOT NULL,
  decided_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ride_abuse_escalations_subject
  ON ride_abuse_escalations (subject_id, decided_at DESC);

CREATE TABLE IF NOT EXISTS ride_abuse_appeals (
  id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  escalation_id  UUID NOT NULL REFERENCES ride_abuse_escalations(id),
  subject_id     UUID NOT NULL REFERENCES users(id),
  reason         TEXT NOT NULL,
  status         VARCHAR(20) NOT NULL DEFAULT 'SUBMITTED'
                 CHECK (status IN ('SUBMITTED', 'IN_REVIEW', 'UPHELD', 'REVERSED', 'REJECTED')),
  review_note    TEXT,
  reviewed_by    UUID REFERENCES users(id),
  submitted_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  reviewed_at    TIMESTAMPTZ,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ride_abuse_appeals_subject
  ON ride_abuse_appeals (subject_id, submitted_at DESC);

-- One open appeal per escalation. A second appeal while the first is still being
-- reviewed is either a duplicate or an attempt to flood the queue, and the
-- controller for courier enforcement already refuses the same case.
CREATE UNIQUE INDEX IF NOT EXISTS uq_ride_abuse_appeals_open_per_escalation
  ON ride_abuse_appeals (escalation_id)
  WHERE status IN ('SUBMITTED', 'IN_REVIEW');

-- +goose Down
DROP TABLE IF EXISTS ride_abuse_appeals;
DROP TABLE IF EXISTS ride_abuse_escalations;
