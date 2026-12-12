-- +goose Up
-- L6 / Perpres 27/2026 Pasal 26 huruf c: the minimum withdrawal amount must be
-- configurable by an administrator. The runtime reads this key and clamps it into
-- [ride_payout_min_withdrawal_floor_idr, ceiling] in domain.RidePayoutMinWithdrawalIDR,
-- so a misconfigured value degrades to a safe one instead of a permissive one.
--
-- 50000 sits above the 10000 floor on purpose: a fresh environment must not start
-- disbursing balances so small that the provider fee exceeds the payout.
INSERT INTO system_configs (key, value, description, category) VALUES
  ('ride_payout_min_withdrawal_idr', '50000', 'Minimum courier ride earnings balance required before a batch payout is disbursed; smaller balances stay pending for a later batch', 'finance')
ON CONFLICT (key) DO UPDATE SET
  value = EXCLUDED.value,
  description = EXCLUDED.description,
  category = EXCLUDED.category,
  updated_at = NOW();

-- +goose Down
DELETE FROM system_configs WHERE key = 'ride_payout_min_withdrawal_idr';
