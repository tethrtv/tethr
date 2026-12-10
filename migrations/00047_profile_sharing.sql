-- +goose Up
ALTER TABLE profiles
    ADD COLUMN share_recent text NOT NULL DEFAULT 'private' CHECK (share_recent IN ('private', 'household', 'public')),
    ADD COLUMN share_ratings text NOT NULL DEFAULT 'private' CHECK (share_ratings IN ('private', 'household', 'public')),
    ADD COLUMN share_favourites text NOT NULL DEFAULT 'private' CHECK (share_favourites IN ('private', 'household', 'public')),
    ADD COLUMN share_year text NOT NULL DEFAULT 'private' CHECK (share_year IN ('private', 'household', 'public'));

ALTER TABLE hidden_items DROP CONSTRAINT hidden_items_section_check;
ALTER TABLE hidden_items ADD CONSTRAINT hidden_items_section_check
    CHECK (section IN ('calendar', 'progress_watched', 'progress_watched_reset', 'progress_collected', 'recommendations', 'comments', 'dropped', 'profile'));

CREATE TABLE profile_follows (
    follower_id bigint NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    profile_id bigint NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    followed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (follower_id, profile_id),
    CHECK (follower_id <> profile_id)
);

CREATE INDEX profile_follows_profile ON profile_follows (profile_id, followed_at DESC);

-- +goose Down
DROP TABLE profile_follows;
DELETE FROM hidden_items WHERE section = 'profile';
ALTER TABLE hidden_items DROP CONSTRAINT hidden_items_section_check;
ALTER TABLE hidden_items ADD CONSTRAINT hidden_items_section_check
    CHECK (section IN ('calendar', 'progress_watched', 'progress_watched_reset', 'progress_collected', 'recommendations', 'comments', 'dropped'));
ALTER TABLE profiles
    DROP COLUMN share_year,
    DROP COLUMN share_favourites,
    DROP COLUMN share_ratings,
    DROP COLUMN share_recent;
