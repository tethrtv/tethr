-- name: DueTVmazeLookups :many
WITH watched AS (SELECT DISTINCT title_id FROM watch_events)
SELECT t.id,
    coalesce((SELECT min(value) FROM external_ids WHERE title_id = t.id AND provider = 'tvdb'), '')::text AS tvdb,
    coalesce((SELECT min(value) FROM external_ids WHERE title_id = t.id AND provider = 'imdb'), '')::text AS imdb
FROM titles t
LEFT JOIN tvmaze_lookups l ON l.title_id = t.id
LEFT JOIN watched w ON w.title_id = t.id
WHERE t.kind = 'show' AND t.merged_into_id IS NULL
  AND NOT EXISTS (SELECT 1 FROM external_ids e WHERE e.title_id = t.id AND e.provider = 'tvmaze')
  AND EXISTS (SELECT 1 FROM external_ids e WHERE e.title_id = t.id AND e.provider IN ('tvdb', 'imdb'))
  AND (l.looked_up_at IS NULL OR l.looked_up_at < now() - interval '30 days')
ORDER BY w.title_id IS NULL, l.looked_up_at NULLS FIRST, t.id
LIMIT $1;

-- name: MarkTVmazeLookup :exec
INSERT INTO tvmaze_lookups (title_id, looked_up_at) VALUES ($1, now())
ON CONFLICT (title_id) DO UPDATE SET looked_up_at = now();

-- name: AddTVmazeID :execrows
INSERT INTO external_ids (title_id, provider, value, source)
SELECT sqlc.arg(title_id)::bigint, 'tvmaze', sqlc.arg(value)::text, 'tvmaze'
WHERE NOT EXISTS (SELECT 1 FROM external_ids WHERE title_id = sqlc.arg(title_id) AND provider = 'tvmaze')
ON CONFLICT DO NOTHING;

-- name: DueTVmazeShows :many
WITH listed AS (
    SELECT unnest(sqlc.arg(ids)::int[]) AS id, unnest(sqlc.arg(updated)::bigint[]) AS updated
), watched AS (
    SELECT DISTINCT title_id FROM watch_events
), linked AS (
    SELECT e.value::int AS id, bool_or(w.title_id IS NOT NULL) AS watched
    FROM external_ids e
    JOIN titles t ON t.id = e.title_id
    LEFT JOIN watched w ON w.title_id = t.id
    WHERE e.provider = 'tvmaze' AND t.kind = 'show' AND t.merged_into_id IS NULL AND e.value ~ '^[0-9]{1,9}$'
    GROUP BY 1
)
SELECT k.id::int AS id, l.updated::bigint AS updated
FROM linked k
JOIN listed l ON l.id = k.id
LEFT JOIN tvmaze_shows s ON s.id = k.id
WHERE s.id IS NULL OR s.updated <> l.updated
ORDER BY s.id IS NULL, NOT k.watched, k.id
LIMIT sqlc.arg(max_shows);

-- name: SaveTVmazeShow :exec
INSERT INTO tvmaze_shows (id, updated, fetched_at) VALUES ($1, $2, now())
ON CONFLICT (id) DO UPDATE SET updated = excluded.updated, fetched_at = now();

-- name: ClearTVmazeEpisodes :exec
DELETE FROM tvmaze_episodes WHERE show_id = sqlc.arg(show_id) OR id = ANY(sqlc.arg(ids)::int[]);

-- name: AddTVmazeEpisodes :copyfrom
INSERT INTO tvmaze_episodes (id, show_id, season, number, kind, airdate, airs_at, runtime_minutes) VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: TVmazeAirings :many
WITH linked AS (
    SELECT DISTINCT ON (e.title_id) e.title_id, e.value::int AS tvmaze_id
    FROM external_ids e
    WHERE e.provider = 'tvmaze' AND e.title_id = ANY(sqlc.arg(show_ids)::bigint[]) AND e.value ~ '^[0-9]{1,9}$'
    ORDER BY e.title_id, e.source = 'wikidata' DESC, e.value::int
)
SELECT l.title_id, m.id, m.season, m.number::int AS number, m.airdate, m.airs_at, m.runtime_minutes
FROM linked l
JOIN tvmaze_episodes m ON m.show_id = l.tvmaze_id
WHERE m.number IS NOT NULL AND m.kind = 'regular'
ORDER BY l.title_id, m.season, m.number;
