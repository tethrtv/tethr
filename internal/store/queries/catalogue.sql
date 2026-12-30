-- name: TitleByID :one
SELECT * FROM titles WHERE id = $1 AND kind = $2;

-- name: TitleBySlug :one
SELECT * FROM titles WHERE slug = $1 AND kind = $2;

-- name: TitleByTMDB :one
SELECT * FROM titles WHERE tmdb_id = $1 AND kind = $2;

-- name: TitleByExternalID :one
SELECT t.*
FROM titles t
JOIN external_ids e ON e.title_id = t.id
WHERE e.provider = $1 AND e.value = $2 AND t.kind = $3;

-- name: CreateTitle :one
INSERT INTO titles (id, kind, slug, tmdb_id)
SELECT n, sqlc.arg(kind), 't-' || n, sqlc.narg(tmdb_id) FROM nextval('catalogue_id') AS n
ON CONFLICT (kind, tmdb_id) DO UPDATE SET updated_at = titles.updated_at
RETURNING *;

-- name: AddExternalID :exec
INSERT INTO external_ids (title_id, provider, value)
SELECT sqlc.arg(title_id)::bigint, sqlc.arg(provider)::text, sqlc.arg(value)::text
WHERE NOT EXISTS (SELECT 1 FROM external_ids WHERE title_id = sqlc.arg(title_id) AND provider = sqlc.arg(provider))
ON CONFLICT DO NOTHING;

-- name: SetTitleTMDB :exec
UPDATE titles SET tmdb_id = $2, updated_at = now() WHERE id = $1 AND tmdb_id IS NULL;

-- name: CatalogueTitles :many
SELECT t.id, t.kind, t.slug, t.name, t.original_name, t.year, t.runtime_minutes, t.released, t.tmdb_id, t.wikidata_id,
    (t.wikidata_deleted_at IS NOT NULL)::bool AS wikidata_deleted,
    coalesce((SELECT min(value) FROM external_ids WHERE title_id = t.id AND provider = 'imdb'), '')::text AS imdb,
    coalesce((SELECT min(value) FROM external_ids WHERE title_id = t.id AND provider = 'tvdb'), '')::text AS tvdb,
    coalesce((SELECT min(value::bigint) FROM external_ids
        WHERE title_id = t.id AND provider = CASE t.kind WHEN 'movie' THEN 'trakt_film' ELSE 'trakt_show' END), 0)::bigint AS trakt,
    coalesce((SELECT array_agg(provider || ' ' || value ORDER BY provider) FROM (
        SELECT provider, min(value) AS value FROM external_ids WHERE title_id = t.id GROUP BY provider) x), '{}')::text[] AS outside
FROM titles t
WHERE t.id = ANY(@ids::bigint[]);

-- name: EpisodeByID :one
SELECT * FROM episodes WHERE id = $1;

-- name: EpisodeByTMDB :one
SELECT * FROM episodes WHERE tmdb_episode_id = $1;

-- name: EpisodeByNumber :one
SELECT * FROM episodes WHERE show_id = $1 AND season_number = $2 AND episode_number = $3 AND removed_at IS NULL;

-- name: CreateEpisode :one
INSERT INTO episodes (show_id, season_number, episode_number)
VALUES ($1, $2, $3)
ON CONFLICT (show_id, season_number, episode_number) WHERE removed_at IS NULL
DO UPDATE SET show_id = episodes.show_id
RETURNING *;

-- name: CatalogueEpisodes :many
SELECT * FROM episodes WHERE id = ANY(@ids::bigint[]);

-- name: SeasonByID :one
SELECT * FROM seasons WHERE id = $1;

-- name: SeasonByNumber :one
SELECT * FROM seasons WHERE show_id = $1 AND season_number = $2;

-- name: CreateSeason :one
INSERT INTO seasons (show_id, season_number)
VALUES ($1, $2)
ON CONFLICT (show_id, season_number) DO UPDATE SET season_number = excluded.season_number
RETURNING *;

-- name: AddShowSeasons :exec
INSERT INTO seasons (show_id, season_number)
SELECT DISTINCT e.show_id, e.season_number FROM episodes e
WHERE e.show_id = $1
  AND NOT EXISTS (SELECT 1 FROM seasons s WHERE s.show_id = e.show_id AND s.season_number = e.season_number)
ON CONFLICT DO NOTHING;

-- name: ShowSeasons :many
SELECT * FROM seasons WHERE show_id = $1 ORDER BY season_number;

-- name: CatalogueSeasons :many
SELECT * FROM seasons WHERE id = ANY(@ids::bigint[]);

-- name: ShowEpisodes :many
SELECT * FROM episodes WHERE show_id = $1 FOR NO KEY UPDATE;

-- name: ReleaseEpisodeIDs :exec
UPDATE episodes SET tmdb_episode_id = NULL
WHERE tmdb_episode_id = ANY(@tmdb_ids::integer[]) AND show_id <> @show_id;

-- name: RemoveEpisode :exec
UPDATE episodes SET removed_at = now() WHERE id = $1;

-- name: UpdateEpisode :exec
UPDATE episodes
SET season_number = $2, episode_number = $3, tmdb_episode_id = $4, first_aired = $5, removed_at = NULL
WHERE id = $1;

-- name: AddOutlineEpisode :exec
INSERT INTO episodes (show_id, season_number, episode_number, tmdb_episode_id, first_aired)
VALUES ($1, $2, $3, $4, $5);

-- name: MergeEpisodeEvents :exec
UPDATE watch_events SET episode_id = sqlc.arg(into_id) WHERE episode_id = sqlc.arg(from_id);

-- name: DropClashingPlayback :exec
DELETE FROM playback p
WHERE p.episode_id = sqlc.arg(from_id)
  AND EXISTS (SELECT 1 FROM playback q WHERE q.profile_id = p.profile_id AND q.episode_id = sqlc.arg(into_id));

-- name: MergeEpisodePlayback :exec
UPDATE playback SET episode_id = sqlc.arg(into_id) WHERE episode_id = sqlc.arg(from_id);

-- name: DropClashingListItems :exec
DELETE FROM list_items l
WHERE l.episode_id = sqlc.arg(from_id)
  AND EXISTS (SELECT 1 FROM list_items m WHERE m.list_id = l.list_id AND m.episode_id = sqlc.arg(into_id));

-- name: MergeEpisodeListItems :exec
UPDATE list_items SET episode_id = sqlc.arg(into_id) WHERE episode_id = sqlc.arg(from_id);

-- name: DropClashingRatings :exec
DELETE FROM ratings r
WHERE r.episode_id = sqlc.arg(from_id)
  AND EXISTS (SELECT 1 FROM ratings s WHERE s.profile_id = r.profile_id AND s.episode_id = sqlc.arg(into_id));

-- name: MergeEpisodeRatings :exec
UPDATE ratings SET episode_id = sqlc.arg(into_id) WHERE episode_id = sqlc.arg(from_id);

-- name: MergeEpisodeWatching :exec
UPDATE watching SET episode_id = sqlc.arg(into_id) WHERE episode_id = sqlc.arg(from_id);

-- name: MergeEpisodeHeldPlays :exec
UPDATE held_plays SET episode_id = sqlc.arg(into_id) WHERE episode_id = sqlc.arg(from_id);

-- name: DeleteEpisode :exec
DELETE FROM episodes WHERE id = $1;

-- name: OutlineDone :exec
UPDATE titles SET outline_refreshed_at = now(), tmdb_missing_at = sqlc.narg(missing_at) WHERE id = $1;

-- name: DueOutlines :many
SELECT t.id, t.tmdb_id
FROM titles t
CROSS JOIN LATERAL (
  SELECT EXISTS (SELECT 1 FROM watch_events w WHERE w.title_id = t.id)
    OR EXISTS (SELECT 1 FROM list_items i JOIN lists l ON l.id = i.list_id WHERE i.title_id = t.id AND l.kind = 'watchlist') AS used
) u
WHERE t.kind = 'show' AND t.tmdb_id IS NOT NULL AND t.merged_into_id IS NULL
  AND (u.used OR t.outline_requested_at > now() - interval '30 days')
  AND (t.outline_refreshed_at IS NULL
    OR t.outline_refreshed_at < now() - CASE
      WHEN EXISTS (
        SELECT 1 FROM episodes e
        WHERE e.show_id = t.id AND e.removed_at IS NULL
          AND (e.first_aired IS NULL OR e.first_aired > current_date - 90)
      ) THEN interval '7 days'
      ELSE interval '30 days'
    END)
ORDER BY u.used DESC, t.outline_refreshed_at NULLS FIRST, t.outline_requested_at
LIMIT $1;

-- name: RequestOutline :exec
UPDATE titles SET outline_requested_at = now()
WHERE id = $1 AND (outline_requested_at IS NULL OR outline_requested_at < now() - interval '1 day');

-- name: DueWikidata :many
SELECT t.id, t.kind, t.tmdb_id, t.wikidata_id, t.wikidata_deleted_at,
    coalesce((SELECT min(value) FROM external_ids WHERE title_id = t.id AND provider = 'imdb'), '')::text AS imdb,
    coalesce((SELECT min(value) FROM external_ids WHERE title_id = t.id AND provider = 'tvdb'), '')::text AS tvdb
FROM titles t
WHERE t.merged_into_id IS NULL
  AND (t.wikidata_checked_at IS NULL
   OR (t.wikidata_id IS NULL OR t.wikidata_deleted_at IS NOT NULL) AND t.wikidata_checked_at < now() - interval '30 days')
ORDER BY t.wikidata_checked_at NULLS FIRST, t.id
LIMIT $1;

-- name: SaveWikidata :exec
UPDATE titles
SET wikidata_id = $2, name = $3, original_name = $4, year = $5, runtime_minutes = $6, released = $7, wikidata_checked_at = now(), wikidata_deleted_at = NULL, updated_at = now()
WHERE id = $1;

-- name: NameSlug :execrows
UPDATE titles t SET slug = sqlc.arg(slug), updated_at = now()
WHERE t.id = sqlc.arg(id) AND t.slug = 't-' || t.id AND NOT EXISTS (SELECT 1 FROM titles o WHERE o.kind = t.kind AND o.slug = sqlc.arg(slug));

-- name: WikidataMissing :exec
UPDATE titles SET wikidata_checked_at = now() WHERE id = $1;

-- name: WikidataDeleted :exec
UPDATE titles SET wikidata_checked_at = now(), wikidata_deleted_at = coalesce(wikidata_deleted_at, now()) WHERE id = $1;

-- name: TitleExternalIDs :many
SELECT provider, value, source FROM external_ids WHERE title_id = $1;

-- name: ExternalIDOwner :one
SELECT e.title_id, e.source, t.kind, t.wikidata_id
FROM external_ids e
JOIN titles t ON t.id = e.title_id
WHERE e.provider = $1 AND e.value = $2;

-- name: ClaimExternalID :exec
INSERT INTO external_ids (title_id, provider, value, source) VALUES ($1, $2, $3, 'wikidata')
ON CONFLICT (provider, value) DO UPDATE SET title_id = excluded.title_id, source = 'wikidata';

-- name: DropExternalID :exec
DELETE FROM external_ids WHERE title_id = $1 AND provider = $2 AND value = $3;

-- name: TitleSharingWikidata :one
SELECT * FROM titles
WHERE kind = $1 AND wikidata_id = $2 AND id <> $3 AND merged_into_id IS NULL
ORDER BY id
LIMIT 1;

-- name: MarkMergedActivity :exec
INSERT INTO activity_marks (profile_id, area, at)
SELECT p.profile_id, a.area, now()
FROM (
    SELECT w.profile_id FROM watch_events w WHERE w.title_id = sqlc.arg(from_id)::bigint
    UNION SELECT b.profile_id FROM playback b WHERE b.title_id = sqlc.arg(from_id)::bigint
    UNION SELECT r.profile_id FROM ratings r WHERE r.title_id = sqlc.arg(from_id)::bigint
    UNION SELECT h.profile_id FROM hidden_items h WHERE h.title_id = sqlc.arg(from_id)::bigint
    UNION SELECT l.profile_id FROM list_items i JOIN lists l ON l.id = i.list_id WHERE i.title_id = sqlc.arg(from_id)::bigint
) p
CROSS JOIN unnest(sqlc.arg(areas)::text[]) AS a (area)
ON CONFLICT (profile_id, area) DO UPDATE SET at = excluded.at;

-- name: MergeTitleEvents :exec
UPDATE watch_events SET title_id = sqlc.arg(into_id) WHERE title_id = sqlc.arg(from_id);

-- name: DropClashingTitlePlayback :exec
DELETE FROM playback p
WHERE p.title_id = sqlc.arg(from_id)
  AND EXISTS (
    SELECT 1 FROM playback q
    WHERE q.profile_id = p.profile_id AND q.title_id = sqlc.arg(into_id) AND q.episode_id IS NOT DISTINCT FROM p.episode_id);

-- name: MergeTitlePlayback :exec
UPDATE playback SET title_id = sqlc.arg(into_id) WHERE title_id = sqlc.arg(from_id);

-- name: MergeTitleWatching :exec
UPDATE watching SET title_id = sqlc.arg(into_id) WHERE title_id = sqlc.arg(from_id);

-- name: CopyTitleSeasons :exec
INSERT INTO seasons (show_id, season_number)
SELECT sqlc.arg(into_id), o.season_number FROM seasons o
WHERE o.show_id = sqlc.arg(from_id)
  AND NOT EXISTS (SELECT 1 FROM seasons n WHERE n.show_id = sqlc.arg(into_id) AND n.season_number = o.season_number)
ON CONFLICT DO NOTHING;

-- name: MergeTitleSeasons :exec
WITH m AS (
    SELECT o.id AS from_id, n.id AS into_id
    FROM seasons o
    JOIN seasons n ON n.show_id = sqlc.arg(into_id) AND n.season_number = o.season_number
    WHERE o.show_id = sqlc.arg(from_id)
), l AS (
    UPDATE list_items i SET season_id = m.into_id FROM m WHERE i.season_id = m.from_id
), r AS (
    UPDATE ratings r SET season_id = m.into_id FROM m WHERE r.season_id = m.from_id
)
UPDATE hidden_items h SET season_id = m.into_id FROM m WHERE h.season_id = m.from_id;

-- name: DropClashingTitleListItems :exec
DELETE FROM list_items l
WHERE l.title_id = sqlc.arg(from_id)
  AND EXISTS (
    SELECT 1 FROM list_items m
    WHERE m.list_id = l.list_id AND m.title_id = sqlc.arg(into_id)
      AND m.season_id IS NOT DISTINCT FROM l.season_id AND m.episode_id IS NOT DISTINCT FROM l.episode_id);

-- name: MergeTitleListItems :exec
UPDATE list_items SET title_id = sqlc.arg(into_id) WHERE title_id = sqlc.arg(from_id);

-- name: DropClashingTitleRatings :exec
DELETE FROM ratings r
WHERE r.title_id = sqlc.arg(from_id)
  AND EXISTS (
    SELECT 1 FROM ratings s
    WHERE s.profile_id = r.profile_id AND s.title_id = sqlc.arg(into_id)
      AND s.season_id IS NOT DISTINCT FROM r.season_id AND s.episode_id IS NOT DISTINCT FROM r.episode_id);

-- name: MergeTitleRatings :exec
UPDATE ratings SET title_id = sqlc.arg(into_id) WHERE title_id = sqlc.arg(from_id);

-- name: DropClashingTitleHidden :exec
DELETE FROM hidden_items h
WHERE h.title_id = sqlc.arg(from_id)
  AND EXISTS (
    SELECT 1 FROM hidden_items g
    WHERE g.profile_id = h.profile_id AND g.section = h.section AND g.title_id = sqlc.arg(into_id)
      AND g.season_id IS NOT DISTINCT FROM h.season_id);

-- name: MergeTitleHidden :exec
UPDATE hidden_items SET title_id = sqlc.arg(into_id) WHERE title_id = sqlc.arg(from_id);

-- name: MergeTitleHeldPlays :exec
UPDATE held_plays SET title_id = sqlc.arg(into_id) WHERE title_id = sqlc.arg(from_id);

-- name: TakeTitleTMDB :one
UPDATE titles t SET tmdb_id = NULL, updated_at = now()
FROM titles old
WHERE t.id = old.id AND t.id = sqlc.arg(from_id) AND t.tmdb_id IS NOT NULL
    AND (SELECT i.tmdb_id FROM titles i WHERE i.id = sqlc.arg(into_id)) IS NULL
RETURNING old.tmdb_id;

-- name: MergeTitleExternalIDs :exec
UPDATE external_ids SET title_id = sqlc.arg(into_id) WHERE title_id = sqlc.arg(from_id);

-- name: MoveEpisode :exec
UPDATE episodes SET show_id = sqlc.arg(into_id) WHERE id = sqlc.arg(id);

-- name: MarkTitleMerged :exec
UPDATE titles SET merged_into_id = sqlc.arg(into_id), updated_at = now()
WHERE id = sqlc.arg(from_id) OR merged_into_id = sqlc.arg(from_id);

-- name: SearchLibrary :many
SELECT t.id
FROM titles t
WHERE t.merged_into_id IS NULL
  AND (t.name ILIKE '%' || sqlc.arg(words)::text || '%' OR t.original_name ILIKE '%' || sqlc.arg(words) || '%')
  AND (sqlc.narg(kind)::text IS NULL OR t.kind = sqlc.narg(kind))
  AND (sqlc.narg(year_from)::int IS NULL OR t.year >= sqlc.narg(year_from))
  AND (sqlc.narg(year_to)::int IS NULL OR t.year <= sqlc.narg(year_to))
  AND t.id IN (
    SELECT w.title_id FROM watch_events w WHERE w.profile_id = sqlc.arg(profile_id)::bigint
    UNION SELECT r.title_id FROM ratings r WHERE r.profile_id = sqlc.arg(profile_id)::bigint
    UNION SELECT p.title_id FROM playback p WHERE p.profile_id = sqlc.arg(profile_id)::bigint
    UNION SELECT i.title_id FROM list_items i JOIN lists l ON l.id = i.list_id WHERE l.profile_id = sqlc.arg(profile_id)::bigint
  )
ORDER BY t.name ILIKE sqlc.arg(words) || '%' DESC, t.name
LIMIT 20;

-- name: TouchListsWithTitles :exec
UPDATE lists SET updated_at = greatest(updated_at, clock_timestamp())
WHERE id IN (SELECT list_id FROM list_items WHERE title_id = ANY(sqlc.arg(ids)::bigint[]));

-- name: TouchListsWithEpisodes :exec
UPDATE lists SET updated_at = greatest(updated_at, clock_timestamp())
WHERE id IN (SELECT list_id FROM list_items WHERE episode_id = ANY(sqlc.arg(ids)::bigint[]));

-- name: MissingClasses :many
WITH RECURSIVE up (qid, depth) AS (
    SELECT q, 0 FROM unnest(@qids::text[]) AS q
    UNION
    SELECT p, up.depth + 1 FROM up JOIN wikidata_classes c ON c.qid = up.qid, unnest(c.parents) AS p
    WHERE up.depth < 12
)
SELECT DISTINCT up.qid::text FROM up
WHERE NOT EXISTS (SELECT 1 FROM wikidata_classes c WHERE c.qid = up.qid)
ORDER BY 1;

-- name: NamesNeeded :many
SELECT DISTINCT q::text FROM titles t, unnest(t.studios || t.networks) AS q
WHERE t.merged_into_id IS NULL AND NOT EXISTS (SELECT 1 FROM wikidata_classes c WHERE c.qid = q)
ORDER BY 1
LIMIT $1;

-- name: ClassLabels :many
SELECT qid, label FROM wikidata_classes WHERE qid = ANY(@qids::text[]) AND label <> '' AND NOT human;

-- name: ClassAncestry :many
WITH RECURSIVE up (qid, depth) AS (
    SELECT q, 0 FROM unnest(@qids::text[]) AS q
    UNION
    SELECT p, up.depth + 1 FROM up JOIN wikidata_classes c ON c.qid = up.qid, unnest(c.parents) AS p
    WHERE up.depth < 12
)
SELECT c.qid, c.country, c.language, c.parents FROM wikidata_classes c
WHERE c.qid IN (SELECT qid FROM up);

-- name: SaveClass :exec
INSERT INTO wikidata_classes (qid, label, country, language, parents, human, checked_at)
VALUES ($1, $2, $3, $4, $5, $6, now())
ON CONFLICT (qid) DO UPDATE
SET label = excluded.label, country = excluded.country, language = excluded.language, parents = excluded.parents, human = excluded.human, checked_at = now();

-- name: SaveTitleFacts :exec
UPDATE titles
SET wikidata_instance_of = @instance_of::text[], wikidata_genres = @raw_genres::text[], wikidata_countries = @raw_countries::text[],
    wikidata_languages = @raw_languages::text[], sitelinks = @sitelinks, started = sqlc.narg(started), ended = sqlc.narg(ended),
    studios = @studios::text[], networks = @networks::text[],
    genres = @genres::text[], type_flags = @type_flags::text[], adult = @adult, sexual_content = @sexual_content, countries = @countries::text[], languages = @languages::text[],
    facts_version = sqlc.narg(facts_version)
WHERE id = @id;

-- name: OutdatedFacts :many
SELECT id, kind, runtime_minutes, wikidata_instance_of, wikidata_genres, wikidata_countries, wikidata_languages
FROM titles
WHERE wikidata_id IS NOT NULL AND wikidata_checked_at IS NOT NULL AND merged_into_id IS NULL AND facts_version IS DISTINCT FROM @version
ORDER BY id
LIMIT @max_titles;

-- name: DeriveTitleFacts :exec
UPDATE titles
SET genres = @genres::text[], type_flags = @type_flags::text[], adult = @adult, sexual_content = @sexual_content, countries = @countries::text[], languages = @languages::text[],
    facts_version = sqlc.narg(facts_version)
WHERE id = @id;

-- name: TitleByWikidata :one
SELECT * FROM titles
WHERE kind = $1 AND wikidata_id = $2 AND merged_into_id IS NULL
ORDER BY id
LIMIT 1;

-- name: AddMissingClass :exec
INSERT INTO wikidata_classes (qid) VALUES ($1) ON CONFLICT (qid) DO NOTHING;

-- name: KnownWikidataItems :many
SELECT wikidata_id::text FROM titles WHERE wikidata_id IS NOT NULL
UNION
SELECT qid FROM wikidata_left_out WHERE checked_at > now() - interval '90 days';

-- name: LeaveOutWikidata :exec
INSERT INTO wikidata_left_out (qid, reason, checked_at) VALUES ($1, $2, now())
ON CONFLICT (qid) DO UPDATE SET reason = excluded.reason, checked_at = now();

-- name: JobRanSince :one
SELECT EXISTS (SELECT 1 FROM job_runs WHERE name = $1 AND ran_at > $2);

-- name: MarkJobRun :exec
INSERT INTO job_runs (name, ran_at) VALUES ($1, now())
ON CONFLICT (name) DO UPDATE SET ran_at = now();

-- name: JobLastRun :one
SELECT ran_at FROM job_runs WHERE name = $1;

-- name: MarkJobRanAt :exec
INSERT INTO job_runs (name, ran_at) VALUES ($1, $2)
ON CONFLICT (name) DO UPDATE SET ran_at = excluded.ran_at;

-- name: FeedCursor :one
SELECT cursor FROM wikidata_feed;

-- name: MoveFeedCursor :exec
UPDATE wikidata_feed SET cursor = $1;

-- name: QueueWikidataEdits :execrows
INSERT INTO wikidata_pending (qid, edited_at, last_edited_at, not_before, logged_out, batch)
SELECT e.qid, e.edited_at, e.last_edited_at, e.edited_at + interval '1 day', e.logged_out, nullif(e.batch, '')
FROM (SELECT unnest(@qids::text[]) AS qid, unnest(@edited_at::timestamptz[]) AS edited_at, unnest(@last_edited_at::timestamptz[]) AS last_edited_at,
        unnest(@logged_out::boolean[]) AS logged_out, unnest(@batch::text[]) AS batch) e
WHERE EXISTS (SELECT 1 FROM titles t WHERE t.wikidata_id = e.qid AND t.merged_into_id IS NULL)
   OR EXISTS (SELECT 1 FROM wikidata_classes c WHERE c.qid = e.qid)
ON CONFLICT (qid) DO UPDATE SET last_edited_at = greatest(wikidata_pending.last_edited_at, excluded.last_edited_at),
    not_before = CASE WHEN wikidata_pending.last_edited_at IS NULL THEN greatest(wikidata_pending.not_before, excluded.not_before) ELSE wikidata_pending.not_before END,
    logged_out = wikidata_pending.logged_out OR excluded.logged_out, batch = coalesce(wikidata_pending.batch, excluded.batch);

-- name: QueueAllWikidata :execrows
INSERT INTO wikidata_pending (qid, edited_at, last_edited_at, not_before)
SELECT qid, now(), NULL, now() FROM (
    SELECT wikidata_id AS qid FROM titles WHERE wikidata_id IS NOT NULL AND merged_into_id IS NULL
    UNION
    SELECT qid FROM wikidata_classes
) q
ON CONFLICT (qid) DO UPDATE SET not_before = least(wikidata_pending.not_before, now()) WHERE wikidata_pending.held IS NULL;

-- name: QueueWikidataRefreshes :execrows
INSERT INTO wikidata_pending (qid, edited_at, last_edited_at, not_before)
SELECT DISTINCT q.qid, now(), NULL::timestamptz, now() FROM (
    (SELECT t.wikidata_id AS qid FROM titles t
     WHERE t.wikidata_id IS NOT NULL AND t.merged_into_id IS NULL AND t.wikidata_deleted_at IS NULL AND t.wikidata_checked_at IS NOT NULL
       AND NOT EXISTS (SELECT 1 FROM wikidata_pending p WHERE p.qid = t.wikidata_id)
     ORDER BY t.wikidata_checked_at, t.id
     LIMIT @titles)
    UNION
    (SELECT c.qid FROM wikidata_classes c
     WHERE NOT EXISTS (SELECT 1 FROM wikidata_pending p WHERE p.qid = c.qid)
     ORDER BY c.checked_at, c.qid
     LIMIT @classes)
    UNION
    SELECT t.wikidata_id FROM titles t
    WHERE t.slug = 't-' || t.id AND t.year IS NOT NULL AND t.wikidata_id IS NOT NULL AND t.merged_into_id IS NULL
      AND t.wikidata_deleted_at IS NULL AND t.wikidata_checked_at < now() - interval '7 days'
) q
WHERE q.qid IS NOT NULL
ON CONFLICT (qid) DO NOTHING;

-- name: WikidataRefreshSizes :one
SELECT (SELECT count(*) FROM titles WHERE wikidata_id IS NOT NULL AND merged_into_id IS NULL AND wikidata_deleted_at IS NULL)::bigint AS titles,
    (SELECT count(*) FROM wikidata_classes)::bigint AS classes;

-- name: DuePendingWikidata :many
SELECT qid, held, logged_out, batch FROM wikidata_pending WHERE not_before <= now()
ORDER BY last_edited_at IS NULL, not_before, qid
LIMIT $1;

-- name: PendingTitles :many
SELECT * FROM titles WHERE wikidata_id = ANY(@qids::text[]) AND merged_into_id IS NULL ORDER BY id;

-- name: PendingClasses :many
SELECT * FROM wikidata_classes WHERE qid = ANY(@qids::text[]);

-- name: HoldWikidata :exec
UPDATE wikidata_pending SET not_before = now() + interval '7 days', held = $2 WHERE qid = $1;

-- name: QueueWikidataNow :exec
INSERT INTO wikidata_pending (qid, edited_at, last_edited_at, not_before)
SELECT unnest(@qids::text[]), now(), NULL::timestamptz, now()
ON CONFLICT (qid) DO UPDATE SET not_before = least(wikidata_pending.not_before, now()) WHERE wikidata_pending.held IS NULL;

-- name: DoneWikidata :exec
DELETE FROM wikidata_pending WHERE qid = @qid AND (last_edited_at IS NULL OR last_edited_at < @fetched_at);

-- name: ClassChecked :exec
UPDATE wikidata_classes SET checked_at = now() WHERE qid = $1;

-- name: RetryWikidataLater :exec
UPDATE wikidata_pending SET not_before = now() + interval '1 hour' WHERE qid = $1;

-- name: RequeueWikidata :exec
UPDATE wikidata_pending
SET edited_at = last_edited_at, not_before = last_edited_at + interval '1 day', held = NULL
WHERE qid = $1;

-- name: ForgetFactsUnder :execrows
WITH RECURSIVE down (qid, depth) AS (
    SELECT @qid::text, 0
    UNION
    SELECT c.qid, down.depth + 1 FROM wikidata_classes c JOIN down ON down.qid = ANY(c.parents)
    WHERE down.depth < 12
)
UPDATE titles
SET facts_version = NULL
WHERE merged_into_id IS NULL AND facts_version IS NOT NULL
  AND (SELECT array_agg(DISTINCT qid) FROM down) && (wikidata_instance_of || wikidata_genres || wikidata_countries || wikidata_languages);

-- name: WikidataItemsOf :many
SELECT DISTINCT wikidata_id::text FROM titles WHERE id = ANY(@ids::bigint[]) AND wikidata_id IS NOT NULL;

-- name: SearchCatalogue :many
WITH q AS (SELECT fold_name(sqlc.arg(words)::text) AS f)
SELECT t.id
FROM titles t, q
WHERE length(q.f) >= 2 AND t.merged_into_id IS NULL AND NOT t.adult
  AND NOT (sqlc.arg(kids)::bool AND t.sexual_content)
  AND (sqlc.narg(kind)::text IS NULL OR t.kind = sqlc.narg(kind))
  AND (sqlc.narg(year_from)::int IS NULL OR t.year >= sqlc.narg(year_from))
  AND (sqlc.narg(year_to)::int IS NULL OR t.year <= sqlc.narg(year_to))
  AND (t.search_name LIKE '%' || q.f || '%' OR t.search_original LIKE '%' || q.f || '%')
ORDER BY (t.search_name = q.f) IS TRUE OR (t.search_original = q.f) IS TRUE DESC,
    (t.search_name LIKE q.f || '%') IS TRUE OR (t.search_original LIKE q.f || '%') IS TRUE DESC,
    t.sitelinks DESC, t.id
LIMIT sqlc.arg(max)::int;

-- name: TitlesNamed :many
WITH q AS (SELECT fold_name(sqlc.arg(name)::text) AS f)
SELECT t.id, coalesce(t.year, 0)::int AS year
FROM titles t, q
WHERE q.f <> '' AND t.kind = sqlc.arg(kind)::text AND t.merged_into_id IS NULL AND NOT t.adult
  AND (t.search_name = q.f OR t.search_original = q.f)
ORDER BY t.sitelinks DESC, t.id;

-- name: LockTitle :one
SELECT * FROM titles WHERE id = $1 FOR UPDATE;

-- name: TitleInUse :one
SELECT (EXISTS (SELECT 1 FROM watch_events WHERE title_id = @id::bigint)
    OR EXISTS (SELECT 1 FROM playback WHERE title_id = @id::bigint)
    OR EXISTS (SELECT 1 FROM watching WHERE title_id = @id::bigint)
    OR EXISTS (SELECT 1 FROM list_items WHERE title_id = @id::bigint)
    OR EXISTS (SELECT 1 FROM hidden_items WHERE title_id = @id::bigint)
    OR EXISTS (SELECT 1 FROM ratings WHERE title_id = @id::bigint)
    OR EXISTS (SELECT 1 FROM held_plays WHERE title_id = @id::bigint)
    OR EXISTS (SELECT 1 FROM library_copies WHERE title_id = @id::bigint)
    OR EXISTS (SELECT 1 FROM episode_orders WHERE show_id = @id::bigint)
    OR EXISTS (SELECT 1 FROM profile_show_settings WHERE show_id = @id::bigint)
    OR EXISTS (SELECT 1 FROM titles WHERE merged_into_id = @id::bigint))::bool AS in_use;

-- name: DetachTitleReview :exec
UPDATE review_entries SET title_id = NULL, cleared_at = coalesce(cleared_at, now()), outcome = coalesce(outcome, 'fixed')
WHERE title_id = $1;

-- name: DeleteTitleEpisodes :exec
DELETE FROM episodes WHERE show_id = $1;

-- name: DeleteTitleSeasons :exec
DELETE FROM seasons WHERE show_id = $1;

-- name: DeleteTitleExternalIDs :exec
DELETE FROM external_ids WHERE title_id = $1;

-- name: DeleteTitle :exec
DELETE FROM titles WHERE id = $1;

-- name: SetTitleTMDBFromWikidata :execrows
UPDATE titles t SET tmdb_id = sqlc.narg(tmdb_id), outline_refreshed_at = NULL, tmdb_missing_at = NULL, updated_at = now()
WHERE t.id = sqlc.arg(id)
  AND NOT EXISTS (SELECT 1 FROM titles o WHERE o.kind = t.kind AND o.tmdb_id = sqlc.narg(tmdb_id) AND o.id <> t.id);

-- name: ReleaseMergedTMDB :exec
UPDATE titles SET tmdb_id = NULL, updated_at = now() WHERE merged_into_id = sqlc.arg(into_id)::bigint AND tmdb_id = sqlc.arg(tmdb_id)::int;

-- name: ForgetEpisodeTMDB :exec
UPDATE episodes SET tmdb_episode_id = NULL WHERE show_id = $1 AND removed_at IS NULL;
