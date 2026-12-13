-- name: AddLibraryCopy :many
INSERT INTO library_copies (household_id, title_id, season_id, episode_id, media_type, resolution, hdr, audio, audio_channels, is_3d, source, added_by, added_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, coalesce(sqlc.narg(added_at), now()))
ON CONFLICT (household_id, title_id, season_id, episode_id, media_type, source, server_id) DO UPDATE
SET resolution = EXCLUDED.resolution, hdr = EXCLUDED.hdr, audio = EXCLUDED.audio, audio_channels = EXCLUDED.audio_channels,
    is_3d = EXCLUDED.is_3d, updated_at = now()
WHERE (library_copies.resolution, library_copies.hdr, library_copies.audio, library_copies.audio_channels, library_copies.is_3d)
    IS DISTINCT FROM (EXCLUDED.resolution, EXCLUDED.hdr, EXCLUDED.audio, EXCLUDED.audio_channels, EXCLUDED.is_3d)
RETURNING (xmax = 0)::bool AS inserted;

-- name: LibraryCopy :one
SELECT * FROM library_copies WHERE id = $1 AND household_id = $2;

-- name: ChangeLibraryCopy :execrows
UPDATE library_copies
SET media_type = $3, resolution = $4, hdr = $5, audio = $6, audio_channels = $7, is_3d = $8, updated_at = now(),
    lent_to = CASE WHEN $3 = 'digital' THEN NULL ELSE lent_to END,
    lent_at = CASE WHEN $3 = 'digital' THEN NULL ELSE lent_at END
WHERE id = $1 AND household_id = $2;

-- name: LendLibraryCopy :execrows
UPDATE library_copies
SET lent_to = sqlc.narg(lent_to), lent_at = CASE WHEN sqlc.narg(lent_to)::text IS NULL THEN NULL ELSE now() END, updated_at = now()
WHERE id = $1 AND household_id = $2 AND (sqlc.narg(lent_to)::text IS NULL OR (source = 'hand' AND media_type <> 'digital'));

-- name: RemoveLibraryCopy :execrows
DELETE FROM library_copies WHERE id = $1 AND household_id = $2;

-- name: LibraryTitles :many
WITH owned AS (
    SELECT c.title_id, min(c.added_at)::timestamptz AS added_at,
        bool_or(c.lent_to IS NOT NULL) AS lent,
        bool_or(c.resolution = 'uhd_4k') AS uhd,
        bool_or(c.media_type IN ('vhs', 'betamax')) AS tape,
        bool_or(c.media_type = sqlc.narg(media)::text OR (sqlc.narg(media)::text = 'uhd' AND c.resolution = 'uhd_4k')) AS has_media,
        bool_or(c.season_id IS NULL AND c.episode_id IS NULL) AS whole,
        count(*) FILTER (WHERE c.season_id IS NULL AND c.episode_id IS NULL) AS whole_copies,
        coalesce(array_agg(DISTINCT coalesce(cs.season_number, ce.season_number)) FILTER (WHERE coalesce(cs.season_number, ce.season_number) > 0), '{}')::integer[] AS seasons,
        coalesce(array_agg(DISTINCT cs.season_number) FILTER (WHERE cs.season_number > 0), '{}')::integer[] AS whole_seasons
    FROM library_copies c
    LEFT JOIN seasons cs ON cs.id = c.season_id
    LEFT JOIN episodes ce ON ce.id = c.episode_id
    WHERE c.household_id = sqlc.arg(household_id)
    GROUP BY c.title_id
), mine AS (
    SELECT w.title_id, count(*) AS plays,
        max(CASE WHEN w.precision = 'none' THEN '-infinity'::timestamptz ELSE w.watched_at END) AS last_watched
    FROM watch_events w
    WHERE w.profile_id = sqlc.arg(viewer)
    GROUP BY w.title_id
), stopped AS (
    SELECT DISTINCT ON (b.title_id) b.title_id, b.progress
    FROM playback b
    WHERE b.profile_id = sqlc.arg(viewer)
    ORDER BY b.title_id, b.paused_at DESC
), rated AS (
    SELECT r.title_id, r.rating FROM ratings r
    WHERE r.profile_id = sqlc.arg(viewer) AND r.season_id IS NULL AND r.episode_id IS NULL
), wanted AS (
    SELECT DISTINCT i.title_id FROM list_items i JOIN lists l ON l.id = i.list_id
    WHERE l.profile_id = sqlc.arg(viewer) AND l.kind = 'watchlist'
), house AS (
    SELECT w.title_id FROM watch_events w JOIN profiles hp ON hp.id = w.profile_id WHERE hp.household_id = sqlc.arg(household_id)
    UNION
    SELECT b.title_id FROM playback b JOIN profiles hp ON hp.id = b.profile_id WHERE hp.household_id = sqlc.arg(household_id)
), episode_copies AS (
    SELECT DISTINCT ec.episode_id FROM library_copies ec WHERE ec.household_id = sqlc.arg(household_id) AND ec.episode_id IS NOT NULL
), seen AS (
    SELECT DISTINCT w.episode_id FROM watch_events w WHERE w.profile_id = sqlc.arg(viewer) AND w.episode_id IS NOT NULL
), shows AS (
    SELECT e.show_id,
        max(e.season_number) FILTER (WHERE e.first_aired <= current_date) AS latest_aired,
        count(*) FILTER (WHERE e.first_aired <= current_date
            AND (o.whole OR e.season_number = ANY(o.whole_seasons) OR ec.episode_id IS NOT NULL)) AS owned_aired,
        count(*) FILTER (WHERE e.first_aired <= current_date
            AND (o.whole OR e.season_number = ANY(o.whole_seasons) OR ec.episode_id IS NOT NULL)
            AND se.episode_id IS NULL) AS owned_unwatched
    FROM owned o
    JOIN episodes e ON e.show_id = o.title_id AND e.removed_at IS NULL AND e.season_number > 0
    LEFT JOIN episode_copies ec ON ec.episode_id = e.id
    LEFT JOIN seen se ON se.episode_id = e.id
    GROUP BY e.show_id
), shown AS MATERIALIZED (
    SELECT t.id, t.kind, t.genres, t.year, o.added_at, o.lent, o.uhd, o.tape, o.whole, o.whole_copies, o.seasons,
        (CASE WHEN t.kind = 'show' THEN coalesce(t.runtime_minutes, 0) * coalesce(sh.owned_aired, 0)
            ELSE coalesce(t.runtime_minutes, 0) END)::integer AS minutes,
        wa.title_id IS NOT NULL AS on_watchlist,
        m.last_watched,
        ho.title_id IS NOT NULL AS household_played,
        sh.latest_aired,
        coalesce(sh.owned_unwatched, 0) AS owned_unwatched,
        coalesce(t.runtime_minutes, 0)::integer AS runtime,
        coalesce(t.search_name, fold_name(t.slug)) AS sort_name,
        coalesce(m.plays, 0) AS plays,
        st.progress,
        ra.rating
    FROM owned o
    JOIN titles t ON t.id = o.title_id
    LEFT JOIN mine m ON m.title_id = t.id
    LEFT JOIN stopped st ON st.title_id = t.id
    LEFT JOIN rated ra ON ra.title_id = t.id
    LEFT JOIN wanted wa ON wa.title_id = t.id
    LEFT JOIN house ho ON ho.title_id = t.id
    LEFT JOIN shows sh ON sh.show_id = t.id
    WHERE NOT (sqlc.arg(for_kids)::bool AND (t.adult OR t.sexual_content))
      AND (sqlc.narg(title_id)::bigint IS NULL OR t.id = sqlc.narg(title_id))
      AND (sqlc.narg(kind)::text IS NULL OR t.kind = sqlc.narg(kind))
      AND (sqlc.narg(media)::text IS NULL OR o.has_media)
      AND (sqlc.narg(genre)::text IS NULL OR sqlc.narg(genre) = ANY(t.genres))
      AND (sqlc.narg(words)::text IS NULL OR t.search_name LIKE '%' || fold_name(sqlc.narg(words)) || '%' OR t.search_original LIKE '%' || fold_name(sqlc.narg(words)) || '%')
      AND (sqlc.narg(added_since)::timestamptz IS NULL OR o.added_at >= sqlc.narg(added_since))
      AND (NOT sqlc.arg(lent_only)::bool OR o.lent)
), picked AS (
    SELECT * FROM shown s
    WHERE (sqlc.narg(letter)::text IS NULL OR upper(left(s.sort_name, 1)) = sqlc.narg(letter)
        OR (sqlc.narg(letter) = '#' AND left(s.sort_name, 1) !~ '[a-z]'))
      AND (NOT sqlc.arg(paused_only)::bool OR s.progress IS NOT NULL)
      AND (NOT sqlc.arg(unwatched_only)::bool OR (s.plays = 0 AND s.progress IS NULL))
      AND (sqlc.narg(min_rating)::smallint IS NULL OR s.rating >= sqlc.narg(min_rating))
      AND (sqlc.narg(shelf)::text IS NULL
        OR (sqlc.narg(shelf) = 'watchlist' AND s.on_watchlist)
        OR (sqlc.narg(shelf) = 'new_season' AND s.kind = 'show' AND NOT s.whole AND s.latest_aired > (SELECT max(n) FROM unnest(s.seasons) AS n))
        OR (sqlc.narg(shelf) = 'unfinished' AND s.kind = 'show' AND s.plays > 0 AND s.owned_unwatched > 0)
        OR (sqlc.narg(shelf) = 'rewatch' AND s.rating >= 8 AND s.last_watched < now() - interval '1 year')
        OR (sqlc.narg(shelf) = 'nobody' AND NOT s.household_played)
        OR (sqlc.narg(shelf) = 'twice' AND s.whole_copies > 1))
)
SELECT p.id, p.kind, p.genres, p.added_at, p.lent, p.plays, coalesce(p.uhd, false)::bool AS uhd, p.tape, p.minutes, p.household_played::bool AS household_played, p.on_watchlist::bool AS on_watchlist,
    (p.kind = 'show' AND NOT p.whole AND coalesce(p.latest_aired > (SELECT max(n) FROM unnest(p.seasons) AS n), false))::bool AS new_season,
    (p.kind = 'show' AND p.plays > 0 AND p.owned_unwatched > 0)::bool AS unfinished,
    coalesce(p.rating >= 8 AND p.last_watched < now() - interval '1 year', false)::bool AS due_rewatch,
    (p.whole_copies > 1)::bool AS twice,
    (p.progress IS NOT NULL)::bool AS paused, coalesce(p.progress, 0)::float8 AS progress, coalesce(p.rating, 0)::smallint AS rating,
    count(*) OVER ()::integer AS total,
    (count(*) FILTER (WHERE p.uhd) OVER ())::integer AS total_uhd,
    (count(*) FILTER (WHERE p.tape) OVER ())::integer AS total_tape,
    (count(*) FILTER (WHERE p.lent) OVER ())::integer AS total_lent,
    coalesce(sum(p.minutes) FILTER (WHERE p.plays = 0) OVER (), 0)::integer AS unwatched_minutes,
    (count(*) FILTER (WHERE p.plays > 0) OVER ())::integer AS total_watched,
    coalesce(sum(p.minutes) FILTER (WHERE NOT p.household_played) OVER (), 0)::integer AS nobody_minutes
FROM picked p
ORDER BY
    CASE WHEN sqlc.arg(sort)::text = 'random' THEN random() END,
    CASE WHEN sqlc.arg(sort)::text = 'title' AND NOT sqlc.arg(descending)::bool THEN p.sort_name END,
    CASE WHEN sqlc.arg(sort)::text = 'title' AND sqlc.arg(descending)::bool THEN p.sort_name END DESC,
    CASE WHEN sqlc.arg(sort)::text = 'year' AND NOT sqlc.arg(descending)::bool THEN p.year END NULLS LAST,
    CASE WHEN sqlc.arg(sort)::text = 'year' AND sqlc.arg(descending)::bool THEN p.year END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort)::text = 'runtime' AND NOT sqlc.arg(descending)::bool THEN nullif(p.runtime, 0) END NULLS LAST,
    CASE WHEN sqlc.arg(sort)::text = 'runtime' AND sqlc.arg(descending)::bool THEN nullif(p.runtime, 0) END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort)::text = 'plays' AND NOT sqlc.arg(descending)::bool THEN p.plays END,
    CASE WHEN sqlc.arg(sort)::text = 'plays' AND sqlc.arg(descending)::bool THEN p.plays END DESC,
    CASE WHEN sqlc.arg(sort)::text = 'plays' THEN p.progress IS NOT NULL END DESC,
    CASE WHEN sqlc.arg(sort)::text = 'rating' AND NOT sqlc.arg(descending)::bool THEN p.rating END NULLS LAST,
    CASE WHEN sqlc.arg(sort)::text = 'rating' AND sqlc.arg(descending)::bool THEN p.rating END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort)::text IN ('', 'added') AND NOT sqlc.arg(descending)::bool THEN p.added_at END,
    p.added_at DESC, p.id DESC
LIMIT sqlc.arg(page_size) OFFSET sqlc.arg(skip);

-- name: LibraryCopiesOf :many
SELECT c.*, s.season_number AS whole_season, e.season_number AS episode_season, e.episode_number
FROM library_copies c
LEFT JOIN seasons s ON s.id = c.season_id
LEFT JOIN episodes e ON e.id = c.episode_id
WHERE c.household_id = sqlc.arg(household_id) AND c.title_id = ANY(sqlc.arg(title_ids)::bigint[])
ORDER BY c.added_at, c.id;

-- name: SeasonSizes :many
SELECT show_id, season_number, count(*)::integer AS episodes
FROM episodes
WHERE show_id = ANY(sqlc.arg(show_ids)::bigint[]) AND removed_at IS NULL AND season_number > 0
GROUP BY show_id, season_number
ORDER BY show_id, season_number;

-- name: CarryTitleCopies :exec
UPDATE library_copies d
SET lent_to = coalesce(d.lent_to, c.lent_to), lent_at = CASE WHEN d.lent_to IS NULL THEN c.lent_at ELSE d.lent_at END,
    resolution = coalesce(d.resolution, c.resolution), hdr = coalesce(d.hdr, c.hdr), audio = coalesce(d.audio, c.audio),
    audio_channels = coalesce(d.audio_channels, c.audio_channels), is_3d = d.is_3d OR c.is_3d,
    added_at = least(d.added_at, c.added_at)
FROM library_copies c
WHERE c.title_id = sqlc.arg(from_id) AND d.title_id = sqlc.arg(into_id)
  AND d.household_id = c.household_id AND d.media_type = c.media_type AND d.source = c.source AND d.server_id IS NOT DISTINCT FROM c.server_id
  AND d.season_id IS NOT DISTINCT FROM c.season_id AND d.episode_id IS NOT DISTINCT FROM c.episode_id;

-- name: CarrySeasonCopies :exec
UPDATE library_copies d
SET lent_to = coalesce(d.lent_to, c.lent_to), lent_at = CASE WHEN d.lent_to IS NULL THEN c.lent_at ELSE d.lent_at END,
    resolution = coalesce(d.resolution, c.resolution), hdr = coalesce(d.hdr, c.hdr), audio = coalesce(d.audio, c.audio),
    audio_channels = coalesce(d.audio_channels, c.audio_channels), is_3d = d.is_3d OR c.is_3d,
    added_at = least(d.added_at, c.added_at)
FROM library_copies c
JOIN seasons o ON o.id = c.season_id
JOIN seasons n ON n.show_id = sqlc.arg(into_id) AND n.season_number = o.season_number
WHERE o.show_id = sqlc.arg(from_id) AND d.season_id = n.id
  AND d.household_id = c.household_id AND d.media_type = c.media_type AND d.source = c.source AND d.server_id IS NOT DISTINCT FROM c.server_id;

-- name: CarryEpisodeCopies :exec
UPDATE library_copies d
SET lent_to = coalesce(d.lent_to, c.lent_to), lent_at = CASE WHEN d.lent_to IS NULL THEN c.lent_at ELSE d.lent_at END,
    resolution = coalesce(d.resolution, c.resolution), hdr = coalesce(d.hdr, c.hdr), audio = coalesce(d.audio, c.audio),
    audio_channels = coalesce(d.audio_channels, c.audio_channels), is_3d = d.is_3d OR c.is_3d,
    added_at = least(d.added_at, c.added_at)
FROM library_copies c
WHERE c.episode_id = sqlc.arg(from_id)::bigint AND d.episode_id = sqlc.arg(into_id)::bigint
  AND d.household_id = c.household_id AND d.media_type = c.media_type AND d.source = c.source AND d.server_id IS NOT DISTINCT FROM c.server_id;

-- name: DropClashingTitleCopies :exec
DELETE FROM library_copies c
WHERE c.title_id = sqlc.arg(from_id)
  AND EXISTS (
    SELECT 1 FROM library_copies d
    WHERE d.household_id = c.household_id AND d.title_id = sqlc.arg(into_id) AND d.media_type = c.media_type AND d.source = c.source AND d.server_id IS NOT DISTINCT FROM c.server_id
      AND d.season_id IS NOT DISTINCT FROM c.season_id AND d.episode_id IS NOT DISTINCT FROM c.episode_id);

-- name: MergeTitleCopies :exec
UPDATE library_copies SET title_id = sqlc.arg(into_id) WHERE title_id = sqlc.arg(from_id);

-- name: MergeSeasonCopies :exec
WITH m AS (
    SELECT o.id AS from_id, n.id AS into_id
    FROM seasons o
    JOIN seasons n ON n.show_id = sqlc.arg(into_id) AND n.season_number = o.season_number
    WHERE o.show_id = sqlc.arg(from_id)
), gone AS (
    DELETE FROM library_copies c USING m
    WHERE c.season_id = m.from_id AND EXISTS (
        SELECT 1 FROM library_copies d
        WHERE d.household_id = c.household_id AND d.season_id = m.into_id AND d.media_type = c.media_type AND d.source = c.source AND d.server_id IS NOT DISTINCT FROM c.server_id)
    RETURNING c.id
)
UPDATE library_copies c SET season_id = m.into_id FROM m
WHERE c.season_id = m.from_id AND c.id NOT IN (SELECT id FROM gone);

-- name: DropClashingEpisodeCopies :exec
DELETE FROM library_copies c
WHERE c.episode_id = sqlc.arg(from_id)::bigint
  AND EXISTS (
    SELECT 1 FROM library_copies d
    WHERE d.household_id = c.household_id AND d.episode_id = sqlc.arg(into_id)::bigint AND d.media_type = c.media_type AND d.source = c.source AND d.server_id IS NOT DISTINCT FROM c.server_id);

-- name: MergeEpisodeCopies :exec
UPDATE library_copies SET episode_id = sqlc.arg(into_id)::bigint WHERE episode_id = sqlc.arg(from_id)::bigint;

-- name: HouseholdTitlePlays :many
SELECT p.id, p.name, p.kind, coalesce(w.plays, 0)::bigint AS plays,
    (w.last_at IS NOT NULL)::bool AS seen, coalesce(w.last_at, 'epoch')::timestamptz AS last_at,
    (b.progress IS NOT NULL)::bool AS paused, coalesce(b.progress, 0)::float8 AS progress, r.rating
FROM profiles p
LEFT JOIN LATERAL (
    SELECT count(*) AS plays, max(we.watched_at) FILTER (WHERE we.precision <> 'none') AS last_at
    FROM watch_events we WHERE we.profile_id = p.id AND we.title_id = sqlc.arg(title_id)
) w ON true
LEFT JOIN LATERAL (
    SELECT pb.progress FROM playback pb WHERE pb.profile_id = p.id AND pb.title_id = sqlc.arg(title_id) ORDER BY pb.paused_at DESC LIMIT 1
) b ON true
LEFT JOIN ratings r ON r.profile_id = p.id AND r.title_id = sqlc.arg(title_id) AND r.season_id IS NULL AND r.episode_id IS NULL
WHERE p.household_id = sqlc.arg(household_id)
ORDER BY p.position, p.id;

-- name: LastTitlePlay :one
SELECT w.watched_at, w.precision, w.action, a.name AS app
FROM watch_events w
LEFT JOIN oauth_grants g ON g.id = w.grant_id
LEFT JOIN apps a ON a.id = g.app_id
WHERE w.profile_id = $1 AND w.title_id = $2 AND w.precision <> 'none'
ORDER BY w.watched_at DESC, w.id DESC
LIMIT 1;

-- name: ShowEpisodesAired :many
SELECT id, season_number, episode_number, first_aired
FROM episodes
WHERE show_id = $1 AND removed_at IS NULL AND season_number > 0
ORDER BY season_number, episode_number;

-- name: WatchedEpisodesOf :many
SELECT DISTINCT episode_id::bigint FROM watch_events
WHERE profile_id = $1 AND title_id = $2 AND episode_id IS NOT NULL;

-- name: TitleListNames :many
SELECT l.id, l.name, l.kind
FROM list_items i
JOIN lists l ON l.id = i.list_id
JOIN profiles o ON o.id = l.profile_id
JOIN profiles v ON v.id = sqlc.arg(profile_id)
WHERE i.title_id = sqlc.arg(title_id) AND i.season_id IS NULL AND i.episode_id IS NULL
  AND ((l.kind = 'watchlist' AND l.profile_id = v.id)
    OR (l.kind = 'custom' AND o.household_id = v.household_id AND (l.profile_id = v.id OR l.privacy <> 'private')))
ORDER BY l.kind = 'watchlist' DESC, l.name;

-- name: AppCopyOf :one
SELECT * FROM library_copies
WHERE household_id = $1 AND title_id = $2 AND season_id IS NOT DISTINCT FROM sqlc.narg(season_id) AND episode_id IS NOT DISTINCT FROM sqlc.narg(episode_id) AND source = 'app'
ORDER BY media_type = sqlc.arg(media_type)::text DESC, id
LIMIT 1;

-- name: RemoveSyncedCopies :many
DELETE FROM library_copies c
WHERE c.household_id = sqlc.arg(household_id) AND c.title_id = sqlc.arg(title_id) AND c.source IN ('app', 'import')
  AND (sqlc.arg(whole)::bool
    OR (sqlc.narg(episode_id)::bigint IS NOT NULL AND c.episode_id = sqlc.narg(episode_id))
    OR (sqlc.narg(season_number)::integer IS NOT NULL AND (
        c.season_id IN (SELECT s.id FROM seasons s WHERE s.show_id = c.title_id AND s.season_number = sqlc.narg(season_number))
        OR c.episode_id IN (SELECT e.id FROM episodes e WHERE e.show_id = c.title_id AND e.season_number = sqlc.narg(season_number))))
    OR (sqlc.narg(episode_id)::bigint IS NULL AND sqlc.narg(season_number)::integer IS NULL AND c.season_id IS NULL AND c.episode_id IS NULL))
RETURNING c.season_id, c.episode_id;

-- name: AiredEpisodesOf :many
SELECT show_id, id, season_number, episode_number, first_aired
FROM episodes
WHERE show_id = ANY(sqlc.arg(show_ids)::bigint[]) AND removed_at IS NULL AND (first_aired IS NULL OR first_aired <= current_date)
ORDER BY show_id, season_number, episode_number;

-- name: OtherCopyOf :one
SELECT EXISTS (
    SELECT 1 FROM library_copies
    WHERE household_id = $1 AND title_id = $2 AND season_id IS NOT DISTINCT FROM sqlc.narg(season_id)
      AND episode_id IS NOT DISTINCT FROM sqlc.narg(episode_id) AND source <> 'app'
)::bool;

-- name: ServerHousehold :one
SELECT h.id FROM households h
JOIN media_servers s ON s.account_id = h.owner_account_id
WHERE s.id = $1;

-- name: HouseholdProfileIDs :many
SELECT id FROM profiles WHERE household_id = $1;

-- name: BeginServerLibrary :exec
UPDATE media_servers SET library_sync = sqlc.arg(sync)::text, library_sync_started_at = now(), library_sync_items = 0 WHERE id = $1 AND revoked_at IS NULL;

-- name: CountServerLibrary :one
UPDATE media_servers SET library_sync_items = library_sync_items + sqlc.arg(items)::integer WHERE id = $1
RETURNING library_sync_items;

-- name: SyncServerCopy :one
INSERT INTO library_copies (household_id, title_id, season_id, episode_id, media_type, resolution, hdr, audio, audio_channels, is_3d, source, server_id, seen_at)
VALUES ($1, $2, NULL, $3, $4, $5, $6, $7, $8, $9, 'server', $10, now())
ON CONFLICT (household_id, title_id, season_id, episode_id, media_type, source, server_id) DO UPDATE
SET resolution = EXCLUDED.resolution, hdr = EXCLUDED.hdr, audio = EXCLUDED.audio, audio_channels = EXCLUDED.audio_channels,
    is_3d = EXCLUDED.is_3d, seen_at = now(),
    updated_at = CASE
        WHEN (library_copies.resolution, library_copies.hdr, library_copies.audio, library_copies.audio_channels, library_copies.is_3d)
            IS DISTINCT FROM (EXCLUDED.resolution, EXCLUDED.hdr, EXCLUDED.audio, EXCLUDED.audio_channels, EXCLUDED.is_3d) THEN now()
        ELSE library_copies.updated_at
    END
RETURNING (xmax = 0)::bool AS inserted, (updated_at = now())::bool AS changed;

-- name: DropUnseenServerCopies :execrows
DELETE FROM library_copies c USING media_servers s
WHERE s.id = $1 AND s.library_sync = sqlc.arg(sync)::text AND c.server_id = s.id AND c.seen_at < s.library_sync_started_at;

-- name: FinishServerLibrary :execrows
UPDATE media_servers SET library_sync = NULL, library_synced_at = now()
WHERE id = $1 AND library_sync = sqlc.arg(sync)::text;

-- name: ServerCopyCount :one
SELECT count(*) FROM library_copies WHERE server_id = $1;

-- name: RemoveServerCopies :execrows
DELETE FROM library_copies WHERE server_id = $1;
