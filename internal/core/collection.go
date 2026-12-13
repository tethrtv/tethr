package core

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tethrtv/tethr/internal/store"
)

type Collected struct {
	Ref  Ref
	Copy CopyChanges
	At   *time.Time
}

type CollectResult struct {
	Added    Counts
	Updated  Counts
	Existing Counts
	Deleted  Counts
	NotFound []Ref
}

type CollectedEpisode struct {
	Season int32
	Number int32
	Copy   Copy
}

type CollectedTitle struct {
	Item     Item
	Copy     Copy
	At       time.Time
	Updated  time.Time
	Episodes []CollectedEpisode
}

func known(v string, allowed []string) string {
	if slices.Contains(allowed, v) {
		return v
	}
	return ""
}

func appCopy(c CopyChanges) CopyChanges {
	media := known(c.Media, MediaTypes)
	if media == "" {
		media = "digital"
	}
	return CopyChanges{
		Media:      media,
		Resolution: known(c.Resolution, Resolutions),
		HDR:        known(c.HDR, HDRTypes),
		Audio:      known(c.Audio, AudioFormats),
		Channels:   known(c.Channels, AudioChannels),
		Is3D:       c.Is3D,
	}
}

func sameCopy(row store.LibraryCopy, c CopyChanges) bool {
	return row.MediaType == c.Media && deref(row.Resolution) == c.Resolution && deref(row.Hdr) == c.HDR &&
		deref(row.Audio) == c.Audio && deref(row.AudioChannels) == c.Channels && row.Is3d == c.Is3D
}

func markCollected(ctx context.Context, q *store.Queries, profileID int64) error {
	household, err := q.HouseholdOf(ctx, profileID)
	if err != nil {
		return err
	}
	for _, id := range household {
		if err := mark(ctx, q, id, "movies.collected_at", "episodes.collected_at"); err != nil {
			return err
		}
	}
	return nil
}

type collectTarget struct {
	season, episode *int64
	kind            string
}

func collectTargets(ctx context.Context, q *store.Queries, r resolved, kind string) ([]collectTarget, error) {
	switch kind {
	case "movie":
		return []collectTarget{{kind: "movie"}}, nil
	case "episode":
		return []collectTarget{{episode: r.episodeID(), kind: "episode"}}, nil
	}
	aired, err := q.AiredEpisodesOf(ctx, []int64{r.title.ID})
	if err != nil {
		return nil, err
	}
	var out []collectTarget
	for _, e := range aired {
		if kind == "show" && e.SeasonNumber == 0 || kind == "season" && (r.season == nil || e.SeasonNumber != r.season.SeasonNumber) {
			continue
		}
		out = append(out, collectTarget{episode: &e.ID, kind: "episode"})
	}
	if len(out) == 0 {
		out = []collectTarget{{season: r.seasonID(), kind: kind}}
	}
	return out, nil
}

func Collect(ctx context.Context, db *pgxpool.Pool, profileID int64, items []Collected) (CollectResult, error) {
	var result CollectResult
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		q := store.New(tx)
		household, err := libraryEditor(ctx, q, profileID)
		if err != nil {
			return err
		}
		for _, item := range items {
			r, err := resolve(ctx, q, item.Ref, true)
			if errors.Is(err, ErrNotFound) {
				result.NotFound = append(result.NotFound, item.Ref)
				continue
			}
			if err != nil {
				return err
			}
			targets, err := collectTargets(ctx, q, r, item.Ref.Kind)
			if err != nil {
				return err
			}
			c := appCopy(item.Copy)
			for _, t := range targets {
				other, err := q.OtherCopyOf(ctx, store.OtherCopyOfParams{HouseholdID: household, TitleID: r.title.ID, SeasonID: t.season, EpisodeID: t.episode})
				if err != nil {
					return err
				}
				existing, err := q.AppCopyOf(ctx, store.AppCopyOfParams{HouseholdID: household, TitleID: r.title.ID, SeasonID: t.season, EpisodeID: t.episode, MediaType: c.Media})
				switch {
				case other && errors.Is(err, pgx.ErrNoRows):
					result.Existing.add(t.kind)
				case errors.Is(err, pgx.ErrNoRows):
					if _, err := q.AddLibraryCopy(ctx, store.AddLibraryCopyParams{
						HouseholdID: household, TitleID: r.title.ID, SeasonID: t.season, EpisodeID: t.episode,
						MediaType: c.Media, Resolution: optional(c.Resolution), Hdr: optional(c.HDR), Audio: optional(c.Audio),
						AudioChannels: optional(c.Channels), Is3d: c.Is3D, Source: "app", AddedBy: &profileID, AddedAt: item.At,
					}); err != nil {
						return err
					}
					result.Added.add(t.kind)
				case err != nil:
					return err
				case sameCopy(existing, c):
					result.Existing.add(t.kind)
				default:
					if _, err := q.ChangeLibraryCopy(ctx, store.ChangeLibraryCopyParams{
						ID: existing.ID, HouseholdID: household, MediaType: c.Media, Resolution: optional(c.Resolution),
						Hdr: optional(c.HDR), Audio: optional(c.Audio), AudioChannels: optional(c.Channels), Is3d: c.Is3D,
					}); err != nil {
						return err
					}
					result.Updated.add(t.kind)
				}
			}
		}
		return markCollected(ctx, q, profileID)
	})
	return result, err
}

func Uncollect(ctx context.Context, db *pgxpool.Pool, profileID int64, refs []Ref) (CollectResult, error) {
	var result CollectResult
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		q := store.New(tx)
		household, err := libraryEditor(ctx, q, profileID)
		if err != nil {
			return err
		}
		for _, ref := range refs {
			r, err := resolve(ctx, q, ref, false)
			if errors.Is(err, ErrNotFound) {
				result.NotFound = append(result.NotFound, ref)
				continue
			}
			if err != nil {
				return err
			}
			params := store.RemoveSyncedCopiesParams{HouseholdID: household, TitleID: r.title.ID, Whole: ref.Kind == "show"}
			switch ref.Kind {
			case "season":
				if r.season != nil {
					params.SeasonNumber = &r.season.SeasonNumber
				}
			case "episode":
				params.EpisodeID = r.episodeID()
			}
			rows, err := q.RemoveSyncedCopies(ctx, params)
			if err != nil {
				return err
			}
			if len(rows) == 0 {
				result.NotFound = append(result.NotFound, ref)
				continue
			}
			for _, row := range rows {
				switch {
				case row.EpisodeID != nil:
					result.Deleted.add("episode")
				case row.SeasonID != nil:
					result.Deleted.add("season")
				default:
					result.Deleted.add(r.title.Kind)
				}
			}
		}
		return markCollected(ctx, q, profileID)
	})
	return result, err
}

func Collection(ctx context.Context, db *pgxpool.Pool, viewer int64, kind string) ([]CollectedTitle, error) {
	q := store.New(db)
	all, err := wholeLibrary(ctx, q, viewer)
	if err != nil {
		return nil, err
	}
	var owned []LibraryEntry
	var shows []int64
	for _, e := range all {
		if e.Item.Title.Kind != kind {
			continue
		}
		owned = append(owned, e)
		if kind == "show" {
			shows = append(shows, e.Item.Title.ID)
		}
	}
	aired, err := q.AiredEpisodesOf(ctx, shows)
	if err != nil {
		return nil, err
	}
	byShow := map[int64][]store.AiredEpisodesOfRow{}
	for _, e := range aired {
		byShow[e.ShowID] = append(byShow[e.ShowID], e)
	}
	out := make([]CollectedTitle, 0, len(owned))
	for _, e := range owned {
		t := CollectedTitle{Item: e.Item, Copy: e.Copies[0], At: e.Copies[0].AddedAt, Updated: e.Copies[0].UpdatedAt}
		for _, c := range e.Copies {
			if kind == "show" && c.AddedAt.After(t.At) || kind != "show" && c.AddedAt.Before(t.At) {
				t.At = c.AddedAt
			}
			if c.UpdatedAt.After(t.Updated) {
				t.Updated = c.UpdatedAt
			}
		}
		if kind == "show" {
			t.Episodes = showCopies(e.Copies, byShow[e.Item.Title.ID])
		}
		out = append(out, t)
	}
	return out, nil
}

func showCopies(copies []Copy, aired []store.AiredEpisodesOfRow) []CollectedEpisode {
	type key struct{ season, number int32 }
	found := map[key]Copy{}
	for _, c := range copies {
		if c.Season != nil && c.Episode != nil {
			found[key{*c.Season, *c.Episode}] = c
		}
	}
	for _, c := range copies {
		if c.Episode != nil {
			continue
		}
		for _, e := range aired {
			k := key{e.SeasonNumber, e.EpisodeNumber}
			whole := c.Season == nil && e.SeasonNumber > 0
			if _, ok := found[k]; !ok && (whole || c.Season != nil && *c.Season == e.SeasonNumber) {
				found[k] = c
			}
		}
	}
	out := make([]CollectedEpisode, 0, len(found))
	for k, c := range found {
		out = append(out, CollectedEpisode{Season: k.season, Number: k.number, Copy: c})
	}
	slices.SortFunc(out, func(a, b CollectedEpisode) int {
		return cmp.Or(cmp.Compare(a.Season, b.Season), cmp.Compare(a.Number, b.Number))
	})
	return out
}
