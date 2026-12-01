-- +goose Up
-- Payment channel breadth. Two changes:
--   1. payment_intents.state accepts UNKNOWN, because a provider status the
--      mapper does not recognize must stay visible for reconciliation instead
--      of being coerced into PAID or FAILED.
--   2. payment_method_catalog carries the real channels as data (card, VA per
--      bank, QRIS, wallets, retail outlets, direct debit) across three
--      acquirers, so availability is a row lookup and never a handler branch.

ALTER TABLE payment_intents DROP CONSTRAINT IF EXISTS payment_intents_state_check;
ALTER TABLE payment_intents ADD CONSTRAINT payment_intents_state_check CHECK (state IN (
    'CREATED','REQUIRES_ACTION','PROCESSING','AUTHORIZED','PAID','CAPTURED','SETTLED',
    'FAILED','CANCELLED','EXPIRED','PARTIALLY_REFUNDED','REFUNDED','CHARGEBACK','UNKNOWN'
));

-- The existing internal ledger row (id-jk / IDR / lapay / internal_ledger) is
-- left untouched: it is the wallet-funded path, not an acquirer channel.
INSERT INTO payment_method_catalog
    (market_code, currency, payment_method, provider, enabled, min_amount_minor, max_amount_minor, risk_context)
VALUES
    -- Midtrans: card, VA, QRIS, wallets, retail.
    ('id-jk','IDR','card','midtrans',TRUE,1000,100000000,'{"channel":"card"}'),
    ('id-jk','IDR','va_bca','midtrans',TRUE,10000,500000000,'{"channel":"bank_transfer","bank":"bca"}'),
    ('id-jk','IDR','va_bni','midtrans',TRUE,10000,500000000,'{"channel":"bank_transfer","bank":"bni"}'),
    ('id-jk','IDR','va_mandiri','midtrans',TRUE,10000,500000000,'{"channel":"bank_transfer","bank":"mandiri"}'),
    ('id-jk','IDR','qris','midtrans',TRUE,1000,10000000,'{"channel":"qris"}'),
    ('id-jk','IDR','ewallet_gopay','midtrans',TRUE,1000,20000000,'{"channel":"ewallet","wallet":"gopay"}'),
    ('id-jk','IDR','ewallet_shopeepay','midtrans',TRUE,1000,20000000,'{"channel":"ewallet","wallet":"shopeepay"}'),
    ('id-jk','IDR','retail_alfamart','midtrans',TRUE,10000,5000000,'{"channel":"retail","outlet":"alfamart"}'),
    ('id-jk','IDR','retail_indomaret','midtrans',TRUE,10000,5000000,'{"channel":"retail","outlet":"indomaret"}'),
    -- Xendit: VA, QRIS, wallets, retail, direct debit.
    ('id-jk','IDR','va_bca','xendit',TRUE,10000,500000000,'{"channel":"bank_transfer","bank":"bca"}'),
    ('id-jk','IDR','va_bni','xendit',TRUE,10000,500000000,'{"channel":"bank_transfer","bank":"bni"}'),
    ('id-jk','IDR','va_mandiri','xendit',TRUE,10000,500000000,'{"channel":"bank_transfer","bank":"mandiri"}'),
    ('id-jk','IDR','qris','xendit',TRUE,1000,10000000,'{"channel":"qris"}'),
    ('id-jk','IDR','ewallet_ovo','xendit',TRUE,1000,20000000,'{"channel":"ewallet","wallet":"ovo"}'),
    ('id-jk','IDR','ewallet_dana','xendit',TRUE,1000,20000000,'{"channel":"ewallet","wallet":"dana"}'),
    ('id-jk','IDR','retail_alfamart','xendit',TRUE,10000,5000000,'{"channel":"retail","outlet":"alfamart"}'),
    ('id-jk','IDR','retail_indomaret','xendit',TRUE,10000,5000000,'{"channel":"retail","outlet":"indomaret"}'),
    ('id-jk','IDR','direct_debit','xendit',TRUE,10000,100000000,'{"channel":"direct_debit"}'),
    -- Doku: card, VA, QRIS, wallets, retail, direct debit.
    ('id-jk','IDR','card','doku',TRUE,1000,100000000,'{"channel":"card"}'),
    ('id-jk','IDR','va_bca','doku',TRUE,10000,500000000,'{"channel":"bank_transfer","bank":"bca"}'),
    ('id-jk','IDR','va_bni','doku',TRUE,10000,500000000,'{"channel":"bank_transfer","bank":"bni"}'),
    ('id-jk','IDR','va_mandiri','doku',TRUE,10000,500000000,'{"channel":"bank_transfer","bank":"mandiri"}'),
    ('id-jk','IDR','qris','doku',TRUE,1000,10000000,'{"channel":"qris"}'),
    ('id-jk','IDR','ewallet_ovo','doku',TRUE,1000,20000000,'{"channel":"ewallet","wallet":"ovo"}'),
    ('id-jk','IDR','ewallet_dana','doku',TRUE,1000,20000000,'{"channel":"ewallet","wallet":"dana"}'),
    ('id-jk','IDR','ewallet_shopeepay','doku',TRUE,1000,20000000,'{"channel":"ewallet","wallet":"shopeepay"}'),
    ('id-jk','IDR','retail_alfamart','doku',TRUE,10000,5000000,'{"channel":"retail","outlet":"alfamart"}'),
    ('id-jk','IDR','direct_debit','doku',TRUE,10000,100000000,'{"channel":"direct_debit"}')
ON CONFLICT (market_code, currency, payment_method, provider) DO UPDATE
    SET enabled = EXCLUDED.enabled,
        min_amount_minor = EXCLUDED.min_amount_minor,
        max_amount_minor = EXCLUDED.max_amount_minor,
        risk_context = EXCLUDED.risk_context,
        version = payment_method_catalog.version + 1,
        updated_at = NOW();

-- +goose Down
-- Down refuses to run while an intent is in UNKNOWN, because dropping the
-- constraint would discard the reason reconciliation still needs to see it.
DELETE FROM payment_method_catalog
 WHERE market_code = 'id-jk' AND currency = 'IDR'
   AND provider IN ('midtrans','xendit','doku');

ALTER TABLE payment_intents DROP CONSTRAINT IF EXISTS payment_intents_state_check;
ALTER TABLE payment_intents ADD CONSTRAINT payment_intents_state_check CHECK (state IN (
    'CREATED','REQUIRES_ACTION','PROCESSING','AUTHORIZED','PAID','CAPTURED','SETTLED',
    'FAILED','CANCELLED','EXPIRED','PARTIALLY_REFUNDED','REFUNDED','CHARGEBACK'
));
