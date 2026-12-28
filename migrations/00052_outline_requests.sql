-- +goose Up
ALTER TABLE titles ADD COLUMN outline_requested_at timestamptz;

-- +goose Down
ALTER TABLE titles DROP COLUMN outline_requested_at;
