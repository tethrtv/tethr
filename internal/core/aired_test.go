package core

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/tethrtv/tethr/internal/dbtest"
)

func TestAired(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	_, ann := household(t, db, "ann")
	shows, err := LookUp(ctx, db, "show", IDs{TMDB: 1396}, true)
	if err != nil || len(shows) != 1 {
		t.Fatal(shows, err)
	}
	past, future := time.Now().AddDate(-1, 0, 0), time.Now().AddDate(0, 1, 0)
	if err := SaveOutline(ctx, db, shows[0].Title.ID, []OutlineEpisode{
		{TMDBID: 1, Season: 0, Number: 1, FirstAired: &past},
		{TMDBID: 2, Season: 1, Number: 1, FirstAired: &past},
		{TMDBID: 3, Season: 1, Number: 2, FirstAired: &past},
		{TMDBID: 4, Season: 1, Number: 3, FirstAired: &future},
		{TMDBID: 5, Season: 2, Number: 1},
	}); err != nil {
		t.Fatal(err)
	}

	show := Ref{Kind: "show", IDs: IDs{TMDB: 1396}}
	aired, err := Aired(ctx, db, ann, show)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range aired.Episodes {
		got = append(got, fmt.Sprintf("%dx%d", e.Season, e.Number))
	}
	if fmt.Sprint(got) != "[0x1 1x1 1x2]" || aired.Show.Title.ID != shows[0].Title.ID {
		t.Errorf("aired = %v for %d", got, aired.Show.Title.ID)
	}
	if aired.Seasons[0] == 0 || aired.Seasons[1] == 0 {
		t.Errorf("season IDs = %v", aired.Seasons)
	}
	if _, err := Aired(ctx, db, ann, Ref{Kind: "show", IDs: IDs{TMDB: 999}}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown show = %v", err)
	}

	one, two, nine := int32(1), int32(2), int32(9)
	episode, err := Describe(ctx, db, ann, Ref{Kind: "episode", Show: show.IDs, Season: &one, Number: &two, OrderedFor: ann})
	if err != nil || episode.Episode == nil || episode.Episode.Number != 2 {
		t.Errorf("episode = %+v, %v", episode.Episode, err)
	}
	if _, err := Describe(ctx, db, ann, Ref{Kind: "episode", Show: show.IDs, Season: &nine, Number: &nine, OrderedFor: ann}); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing episode = %v", err)
	}
	if after, _ := Aired(ctx, db, ann, show); len(after.Episodes) != 3 {
		t.Errorf("describing a missing episode added one: %d", len(after.Episodes))
	}

	if err := PickEpisodeOrder(ctx, db, ann, "tmdb-1396", &EpisodeOrder{TMDBGroupID: "dvd", TMDBType: 3, Episodes: []OrderEntry{
		{TMDBID: 3, ShowTMDBID: 1396, Season: 1, Number: 1},
		{TMDBID: 2, ShowTMDBID: 1396, Season: 2, Number: 1},
	}}); err != nil {
		t.Fatal(err)
	}
	ordered, err := Aired(ctx, db, ann, show)
	if err != nil || len(ordered.Episodes) != 2 || ordered.Episodes[1].Season != 2 || len(ordered.Seasons) != 0 {
		t.Errorf("in a chosen order = %+v, %v", ordered, err)
	}
	if other, _ := Aired(ctx, db, 0, show); len(other.Seasons) == 0 {
		t.Errorf("aired order lost its season IDs: %+v", other)
	}
}
