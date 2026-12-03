-- +goose NO TRANSACTION
SET lock_timeout = '5s';
ALTER TABLE users ADD COLUMN tier TEXT;
UPDATE users SET tier = 'basic';
