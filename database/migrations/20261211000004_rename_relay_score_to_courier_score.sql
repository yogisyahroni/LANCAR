-- +goose Up
-- COURIER-2026-006 (owner decision 5, 2026-12-11): the relay chain is a
-- cancelled design and the score that outlived it is a courier quality score.
-- Renaming the column and the history table makes the schema say what the
-- data is instead of carrying a dead feature's name.
--
-- Rollout note: the API JSON keys gain `courier_score` as the authoritative
-- name in the same push; `relay_score` stays served as a deprecated alias for
-- one release window so installed Android clients keep rendering their
-- performance screen. Removing the alias is a separate, explicit step.

ALTER TABLE courier_profiles
  RENAME COLUMN relay_score TO courier_score;

ALTER TABLE relay_score_history
  RENAME TO courier_score_history;

-- +goose Down
ALTER TABLE courier_score_history
  RENAME TO relay_score_history;

ALTER TABLE courier_profiles
  RENAME COLUMN courier_score TO relay_score;
