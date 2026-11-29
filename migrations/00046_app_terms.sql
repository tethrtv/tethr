-- +goose Up
ALTER TABLE apps ADD COLUMN terms_version text;

CREATE TABLE app_terms_acceptances (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    app_id bigint NOT NULL REFERENCES apps (id) ON DELETE CASCADE,
    account_id bigint REFERENCES accounts (id) ON DELETE SET NULL,
    version text NOT NULL,
    accepted_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX app_terms_acceptances_app ON app_terms_acceptances (app_id, accepted_at DESC);

-- +goose Down
DROP TABLE app_terms_acceptances;
ALTER TABLE apps DROP COLUMN terms_version;
