-- +goose Up
ALTER TABLE external_ids DROP CONSTRAINT external_ids_source_check;
ALTER TABLE external_ids ADD CONSTRAINT external_ids_source_check CHECK (source IN ('app', 'wikidata', 'tvmaze'));

CREATE TABLE tvmaze_lookups (
    title_id bigint PRIMARY KEY REFERENCES titles (id) ON DELETE CASCADE,
    looked_up_at timestamptz NOT NULL
);

CREATE TABLE tvmaze_shows (
    id integer PRIMARY KEY,
    updated bigint NOT NULL,
    fetched_at timestamptz NOT NULL
);

CREATE TABLE tvmaze_episodes (
    id integer PRIMARY KEY,
    show_id integer NOT NULL REFERENCES tvmaze_shows (id) ON DELETE CASCADE,
    season integer NOT NULL,
    number integer,
    kind text NOT NULL,
    airdate date,
    airs_at timestamptz,
    runtime_minutes integer
);

CREATE INDEX tvmaze_episodes_show ON tvmaze_episodes (show_id, season, number);
CREATE INDEX tvmaze_episodes_airdate ON tvmaze_episodes (airdate);

-- +goose Down
DROP TABLE tvmaze_episodes;
DROP TABLE tvmaze_shows;
DROP TABLE tvmaze_lookups;
DELETE FROM external_ids WHERE source = 'tvmaze';
ALTER TABLE external_ids DROP CONSTRAINT external_ids_source_check;
ALTER TABLE external_ids ADD CONSTRAINT external_ids_source_check CHECK (source IN ('app', 'wikidata'));
