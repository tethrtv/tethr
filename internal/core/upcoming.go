package core

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tethrtv/tethr/internal/store"
)

const upcomingDays = 7

type UpcomingEntry struct {
	Show      Item
	Episode   Airing
	Watchlist bool
}

func Upcoming(ctx context.Context, db *pgxpool.Pool, profileID int64) ([]UpcomingEntry, error) {
	return upcoming(ctx, store.New(db), profileID, time.Now().UTC().Truncate(24*time.Hour))
}

type followedShows struct {
	ids           []int64
	started       map[int64]bool
	watched       map[int64]bool
	hiddenSeasons map[int64][]int32
	airings       map[int64][]Airing
}

func followed(ctx context.Context, q *store.Queries, profileID int64) (followedShows, error) {
	f := followedShows{started: map[int64]bool{}, watched: map[int64]bool{}}
	rows, err := q.WatchedEpisodes(ctx, store.WatchedEpisodesParams{ProfileID: profileID})
	if err != nil {
		return f, err
	}
	hidden, hiddenSeasons, err := hiddenFromUpNext(ctx, q, profileID)
	if err != nil {
		return f, err
	}
	f.hiddenSeasons = hiddenSeasons
	for _, r := range rows {
		f.watched[*r.EpisodeID] = true
		if !f.started[r.TitleID] && !hidden[r.TitleID] {
			f.started[r.TitleID] = true
			f.ids = append(f.ids, r.TitleID)
		}
	}
	listed, err := q.WatchlistShows(ctx, profileID)
	if err != nil {
		return f, err
	}
	for _, id := range listed {
		if !f.started[id] && !hidden[id] {
			f.ids = append(f.ids, id)
		}
	}
	episodes, err := showEpisodes(ctx, q, profileID, f.ids)
	if err != nil {
		return f, err
	}
	outline, err := q.OutlineEpisodes(ctx, f.ids)
	if err != nil {
		return f, err
	}
	known := map[int64]bool{}
	for _, list := range episodes {
		for _, e := range list {
			known[e.ID] = true
		}
	}
	// Episode groups lag behind new episodes, so ones missing from a chosen order keep their TMDB numbers.
	for _, e := range outline {
		if !known[e.ID] {
			episodes[e.ShowID] = append(episodes[e.ShowID], OrderedEpisode{Episode: e, Season: e.SeasonNumber, Number: e.EpisodeNumber})
		}
	}
	f.airings, err = airings(ctx, q, f.ids, episodes)
	return f, err
}

func (f followedShows) skip(id int64, a Airing) bool {
	return a.Season == 0 || a.Date == nil || (a.ID != 0 && f.watched[a.ID]) || slices.Contains(f.hiddenSeasons[id], a.Season) ||
		!f.started[id] && a.Number != 1
}

func upcoming(ctx context.Context, q *store.Queries, profileID int64, today time.Time) ([]UpcomingEntry, error) {
	f, err := followed(ctx, q, profileID)
	if err != nil {
		return nil, err
	}
	showIDs := f.ids

	week := today.AddDate(0, 0, upcomingDays)
	since := today.AddDate(0, 0, -1)
	var entries []UpcomingEntry
	for _, id := range showIDs {
		var soon []Airing
		var later *Airing
		for _, e := range f.airings[id] {
			switch {
			case f.skip(id, e), e.Date.Before(since):
				continue
			case !e.Date.After(week):
				soon = append(soon, e)
			case later == nil || e.Date.Before(*later.Date):
				later = &e
			}
		}
		if len(soon) == 0 && later != nil {
			soon = append(soon, *later)
		}
		for _, e := range soon {
			entries = append(entries, UpcomingEntry{Show: Item{Title: store.CatalogueTitlesRow{ID: id}}, Episode: e, Watchlist: !f.started[id]})
		}
	}
	slices.SortStableFunc(entries, func(a, b UpcomingEntry) int {
		return cmp.Or(a.Episode.Date.Compare(*b.Episode.Date), cmp.Compare(a.Show.Title.ID, b.Show.Title.ID), cmp.Compare(a.Episode.Season, b.Episode.Season), cmp.Compare(a.Episode.Number, b.Episode.Number))
	})

	c, err := loadCatalogue(ctx, q, 0, showIDs, nil)
	if err != nil {
		return nil, err
	}
	for i := range entries {
		entries[i].Show = c.item(entries[i].Show.Title.ID, nil, nil)
	}
	return entries, nil
}
