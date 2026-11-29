-- +goose Up
-- Gender is nullable: the web and Android registration forms require it, but the
-- API keeps accepting requests without it so older app builds do not break.
ALTER TABLE users ADD COLUMN IF NOT EXISTS gender VARCHAR(16);

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_gender_check;
ALTER TABLE users ADD CONSTRAINT users_gender_check
    CHECK (gender IS NULL OR gender IN ('male', 'female', 'other'));

-- +goose Down
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_gender_check;
ALTER TABLE users DROP COLUMN IF EXISTS gender;
