-- +goose Up
ALTER TABLE profiles ADD COLUMN calendar_token text UNIQUE;

-- +goose Down
ALTER TABLE profiles DROP COLUMN calendar_token;
