package core

import (
	"context"
	"time"

	"github.com/tethrtv/tethr/internal/store"
)

type AiredShow struct {
	Show Item
	// Season rows follow the aired order, so a show in an order the profile chose has none here.
	Seasons  map[int32]int64
	Episodes []OrderedEpisode
}

func Aired(ctx context.Context, db store.DBTX, profileID int64, show Ref) (AiredShow, error) {
	q := store.New(db)
	r, err := resolve(ctx, q, show, false)
	if err != nil {
		return AiredShow{}, err
	}
	if r.title.Kind != "show" {
		return AiredShow{}, ErrNotFound
	}
	out := AiredShow{Seasons: map[int32]int64{}, Episodes: []OrderedEpisode{}}
	if out.Show, err = describe(ctx, q, 0, resolved{title: r.title}); err != nil {
		return AiredShow{}, err
	}
	episodes, err := showEpisodes(ctx, q, profileID, []int64{r.title.ID})
	if err != nil {
		return AiredShow{}, err
	}
	now := time.Now()
	reordered := false
	for _, e := range episodes[r.title.ID] {
		reordered = reordered || e.Season != e.SeasonNumber || e.Number != e.EpisodeNumber
		if e.FirstAired != nil && !e.FirstAired.After(now) {
			out.Episodes = append(out.Episodes, e)
		}
	}
	if reordered {
		return out, nil
	}
	seasons, err := q.ShowSeasons(ctx, r.title.ID)
	if err != nil {
		return AiredShow{}, err
	}
	for _, s := range seasons {
		out.Seasons[s.SeasonNumber] = s.ID
	}
	return out, nil
}

func Describe(ctx context.Context, db store.DBTX, profileID int64, ref Ref) (Item, error) {
	q := store.New(db)
	r, err := resolve(ctx, q, ref, false)
	if err != nil {
		return Item{}, err
	}
	return describe(ctx, q, profileID, r)
}
