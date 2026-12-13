-- +goose Up
CREATE TABLE library_copies (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    household_id bigint NOT NULL REFERENCES households (id) ON DELETE CASCADE,
    title_id bigint NOT NULL REFERENCES titles (id),
    season_id bigint REFERENCES seasons (id),
    episode_id bigint REFERENCES episodes (id),
    media_type text NOT NULL CHECK (media_type IN ('digital', 'bluray', 'hddvd', 'dvd', 'vcd', 'vhs', 'betamax', 'laserdisc')),
    resolution text CHECK (resolution IN ('uhd_4k', 'hd_1080p', 'hd_1080i', 'hd_720p', 'sd_480p', 'sd_480i', 'sd_576p', 'sd_576i')),
    hdr text CHECK (hdr IN ('dolby_vision', 'hdr10', 'hdr10_plus', 'hlg')),
    audio text,
    audio_channels text,
    is_3d boolean NOT NULL DEFAULT false,
    source text NOT NULL CHECK (source IN ('hand', 'app', 'import', 'server')),
    added_by bigint REFERENCES profiles (id) ON DELETE SET NULL,
    import_id bigint REFERENCES imports (id) ON DELETE SET NULL,
    server_id bigint REFERENCES media_servers (id) ON DELETE CASCADE,
    seen_at timestamptz,
    lent_to text CHECK (char_length(lent_to) BETWEEN 1 AND 60),
    lent_at timestamptz,
    added_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((lent_to IS NULL) = (lent_at IS NULL)),
    CHECK (episode_id IS NULL OR season_id IS NULL),
    CHECK ((source = 'server') = (server_id IS NOT NULL)),
    UNIQUE NULLS NOT DISTINCT (household_id, title_id, season_id, episode_id, media_type, source, server_id)
);

CREATE INDEX library_copies_title ON library_copies (title_id);
CREATE INDEX library_copies_season ON library_copies (season_id) WHERE season_id IS NOT NULL;
CREATE INDEX library_copies_episode ON library_copies (episode_id) WHERE episode_id IS NOT NULL;
CREATE INDEX library_copies_import ON library_copies (import_id) WHERE import_id IS NOT NULL;
CREATE INDEX library_copies_server ON library_copies (server_id, seen_at) WHERE server_id IS NOT NULL;

ALTER TABLE media_servers
    ADD COLUMN library_sync text,
    ADD COLUMN library_sync_started_at timestamptz,
    ADD COLUMN library_sync_items integer NOT NULL DEFAULT 0,
    ADD COLUMN library_synced_at timestamptz;

-- +goose Down
ALTER TABLE media_servers
    DROP COLUMN library_sync,
    DROP COLUMN library_sync_started_at,
    DROP COLUMN library_sync_items,
    DROP COLUMN library_synced_at;
DROP TABLE library_copies;
