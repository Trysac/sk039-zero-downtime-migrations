-- +goose Up
SET lock_timeout = '5s';
ALTER TABLE users RENAME COLUMN nick TO handle;
-- +goose Down
ALTER TABLE users RENAME COLUMN handle TO nick;
