-- OTP codes are now stored hashed, so the column must hold a 64-character digest.
--
-- Before this migration otp_logs.code was VARCHAR(10) and held the six digits
-- verbatim (postgres_repository.go:334 matched them in SQL at :340). Anyone able
-- to read that table - a support query, a backup, a lagging replica - could take a
-- code still inside its five-minute window and log in as that phone number.
--
-- auth-service now writes HashOTPCode(code) instead: HMAC-SHA256 with
-- OTP_HASH_PEPPER (internal/service/otp_utils.go:54), hex encoded, 64 characters.
-- The hash is deterministic, so the existing lookup by (phone_number, code) keeps
-- working - it compares hashes now, and VerifyOTP could stay unchanged.
--
-- VARCHAR(10) would reject every one of those inserts with 22001
-- (value too long for type character varying), so login and password reset would
-- fail outright on a database built from migrations. Hence the widening.
--
-- Existing rows are left alone on purpose: a six-digit value cannot be converted
-- into a hash (the code is not recoverable from anything), and every OTP expires
-- within five minutes, so those rows stop being matchable immediately and are
-- swept by the normal expiry path. Widening does not truncate anything.

-- +goose Up
ALTER TABLE otp_logs
    ALTER COLUMN code TYPE VARCHAR(64);

-- +goose Down
-- Shrinking back would truncate any hash already stored, which silently breaks
-- every in-flight OTP. The down migration therefore refuses rather than destroying
-- data, and an operator rolling back must clear otp_logs first on purpose.
-- (Deliberately no ALTER here.)
