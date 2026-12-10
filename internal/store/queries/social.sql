-- name: ProfileTimeZone :one
SELECT coalesce(a.time_zone, 'UTC')::text
FROM profiles p
JOIN households h ON h.id = p.household_id
JOIN accounts a ON a.id = h.owner_account_id
WHERE p.id = $1;

-- name: ProfileRecentPlays :many
SELECT w.title_id, w.episode_id, w.watched_at, w.precision
FROM watch_events w
JOIN titles t ON t.id = w.title_id
WHERE w.profile_id = $1 AND w.precision <> 'none'
  AND NOT EXISTS (SELECT 1 FROM hidden_items h WHERE h.profile_id = w.profile_id AND h.section = 'profile' AND h.title_id = w.title_id)
  AND NOT (sqlc.arg(for_kids)::bool AND (t.adult OR t.sexual_content))
ORDER BY w.watched_at DESC, w.id DESC
LIMIT sqlc.arg(lim);

-- name: ProfilePlayYears :many
SELECT DISTINCT extract(year FROM w.watched_at AT TIME ZONE CASE w.precision WHEN 'day' THEN 'UTC' ELSE sqlc.arg(tz)::text END)::int AS year
FROM watch_events w
JOIN titles t ON t.id = w.title_id
WHERE w.profile_id = $1 AND w.precision <> 'none'
  AND NOT EXISTS (SELECT 1 FROM hidden_items h WHERE h.profile_id = w.profile_id AND h.section = 'profile' AND h.title_id = w.title_id)
  AND NOT (sqlc.arg(for_kids)::bool AND (t.adult OR t.sexual_content))
ORDER BY year DESC;

-- name: ProfileTitleRatings :many
SELECT r.title_id, r.rating, r.rated_at
FROM ratings r
JOIN titles t ON t.id = r.title_id
WHERE r.profile_id = $1 AND r.season_id IS NULL AND r.episode_id IS NULL
  AND r.rating >= sqlc.arg(at_least)::smallint
  AND NOT EXISTS (SELECT 1 FROM hidden_items h WHERE h.profile_id = r.profile_id AND h.section = 'profile' AND h.title_id = r.title_id)
  AND NOT (sqlc.arg(for_kids)::bool AND (t.adult OR t.sexual_content))
ORDER BY CASE WHEN sqlc.arg(best_first)::bool THEN r.rating END DESC, r.rated_at DESC, r.id DESC
LIMIT sqlc.arg(lim);

-- name: TitlesOffProfile :many
SELECT title_id FROM hidden_items WHERE profile_id = $1 AND section = 'profile';

-- name: AdultTitleIDs :many
SELECT id FROM titles WHERE id = ANY(sqlc.arg(ids)::bigint[]) AND (adult OR sexual_content);

-- name: OffProfile :one
SELECT EXISTS (SELECT 1 FROM hidden_items WHERE profile_id = $1 AND section = 'profile' AND title_id = $2 AND season_id IS NULL);

-- name: FollowProfile :exec
INSERT INTO profile_follows (follower_id, profile_id) VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: UnfollowProfile :execrows
DELETE FROM profile_follows WHERE follower_id = $1 AND profile_id = $2;

-- name: FollowsProfile :one
SELECT EXISTS (SELECT 1 FROM profile_follows WHERE follower_id = $1 AND profile_id = $2);

-- name: FollowedProfiles :many
SELECT p.username, p.name, p.private, p.kind, f.followed_at
FROM profile_follows f
JOIN profiles p ON p.id = f.profile_id
WHERE f.follower_id = $1
ORDER BY f.followed_at DESC, p.id;

-- name: ProfileFollowers :many
SELECT p.username, p.name, p.private, p.kind, f.followed_at
FROM profile_follows f
JOIN profiles p ON p.id = f.follower_id
WHERE f.profile_id = $1
ORDER BY f.followed_at DESC, p.id;

-- name: FollowedPlays :many
SELECT p.username, p.name, p.private, w.title_id, w.episode_id, w.watched_at, w.precision,
  coalesce(a.time_zone, 'UTC')::text AS time_zone
FROM profile_follows f
JOIN profiles p ON p.id = f.profile_id
JOIN households h ON h.id = p.household_id
JOIN accounts a ON a.id = h.owner_account_id
JOIN watch_events w ON w.profile_id = p.id
WHERE f.follower_id = $1 AND p.share_recent = 'public' AND p.kind IN ('owner', 'person')
  AND w.precision <> 'none' AND w.watched_at > sqlc.arg(since)
  AND NOT EXISTS (SELECT 1 FROM hidden_items x WHERE x.profile_id = p.id AND x.section = 'profile' AND x.title_id = w.title_id)
ORDER BY w.watched_at DESC, w.id DESC
LIMIT sqlc.arg(lim);

-- name: FollowedRatings :many
SELECT p.username, p.name, p.private, r.title_id, r.rating, r.rated_at,
  coalesce(a.time_zone, 'UTC')::text AS time_zone
FROM profile_follows f
JOIN profiles p ON p.id = f.profile_id
JOIN households h ON h.id = p.household_id
JOIN accounts a ON a.id = h.owner_account_id
JOIN ratings r ON r.profile_id = p.id
WHERE f.follower_id = $1 AND p.share_ratings = 'public' AND p.kind IN ('owner', 'person')
  AND r.season_id IS NULL AND r.episode_id IS NULL AND r.rated_at > sqlc.arg(since)
  AND NOT EXISTS (SELECT 1 FROM hidden_items x WHERE x.profile_id = p.id AND x.section = 'profile' AND x.title_id = r.title_id)
ORDER BY r.rated_at DESC, r.id DESC
LIMIT sqlc.arg(lim);
