-- +goose Up
ALTER TABLE apps ADD COLUMN suspended_at timestamptz, ADD COLUMN suspended_reason text,
    ADD CONSTRAINT apps_suspension CHECK ((suspended_at IS NULL) = (suspended_reason IS NULL));

-- +goose Down
ALTER TABLE apps DROP CONSTRAINT apps_suspension, DROP COLUMN suspended_at, DROP COLUMN suspended_reason;
