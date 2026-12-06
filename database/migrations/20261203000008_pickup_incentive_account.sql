-- RH-006: ride pickup incentive expense account.
--
-- The promo-funded part of a pickup incentive is a real expense, but it is not
-- a courier payout and it is not a commission discount. Mixing it into either
-- account would make the ride settlement journal disagree with the offer
-- snapshot, so it gets its own expense account.
--
-- +goose Up
INSERT INTO chart_of_accounts (account_code, account_name, account_type, description)
VALUES ('5007', 'pickup_incentive_expense', 'Expense',
        'Promo-funded pickup incentive paid to the driver on ride settlement')
ON CONFLICT (account_code) DO NOTHING;

-- +goose Down
DELETE FROM chart_of_accounts WHERE account_code = '5007';
