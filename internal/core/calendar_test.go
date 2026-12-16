package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/tethrtv/tethr/internal/dbtest"
)

func TestCalendarFeed(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	caller, _, _ := connectedProfile(t, db)
	profile := caller.ProfileID
	ep := func(show int64, season, number int32) Ref {
		return Ref{Kind: "episode", Show: IDs{TMDB: show}, Season: &season, Number: &number}
	}
	watch := func(r Ref) int64 {
		t.Helper()
		res, err := ScrobbleStop(ctx, db, caller, Scrobble{Ref: r, Progress: 100})
		if err != nil {
			t.Fatal(err)
		}
		return res.Item.Title.ID
	}
	outline := func(show int64, episodes []OutlineEpisode) {
		t.Helper()
		if err := SaveOutline(ctx, db, show, episodes); err != nil {
			t.Fatal(err)
		}
	}

	watching := watch(ep(1396, 1, 1))
	outline(watching, []OutlineEpisode{
		{TMDBID: 101, Season: 1, Number: 1, FirstAired: aired(300)},
		{TMDBID: 102, Season: 1, Number: 2, FirstAired: aired(-2)},
		{TMDBID: 103, Season: 1, Number: 3, FirstAired: aired(-9)},
		{TMDBID: 104, Season: 1, Number: 4},
		{TMDBID: 105, Season: 1, Number: 6, FirstAired: aired(-200)},
		{TMDBID: 900, Season: 0, Number: 1, FirstAired: aired(-1)},
	})
	dropped := watch(ep(1400, 1, 1))
	outline(dropped, []OutlineEpisode{{TMDBID: 302, Season: 1, Number: 2, FirstAired: aired(-3)}})
	if err := HideFromUpNext(ctx, db, profile, dropped); err != nil {
		t.Fatal(err)
	}
	if _, err := AddToWatchlist(ctx, db, profile, []Listing{{Ref: Ref{Kind: "show", IDs: IDs{TMDB: 2000}}}}); err != nil {
		t.Fatal(err)
	}
	list, _ := Watchlist(ctx, db, profile, "")
	wanted := list[0].Item.Title.ID
	outline(wanted, []OutlineEpisode{
		{TMDBID: 401, Season: 1, Number: 1, FirstAired: aired(-5)},
		{TMDBID: 402, Season: 1, Number: 2, FirstAired: aired(-6)},
	})

	airs := aired(-2).Add(26 * time.Hour)
	for _, sql := range []struct {
		q    string
		args []any
	}{
		{`INSERT INTO external_ids (title_id, provider, value, source) VALUES ($1, 'tvmaze', '500', 'wikidata')`, []any{watching}},
		{`INSERT INTO tvmaze_shows (id, updated, fetched_at) VALUES (500, 1, now())`, nil},
		{`INSERT INTO tvmaze_episodes (id, show_id, season, number, kind, airdate, airs_at, runtime_minutes) VALUES
			(5002, 500, 1, 2, 'regular', $1, $2, 58), (5003, 500, 1, 3, 'regular', $3, NULL, NULL), (5004, 500, 1, 4, 'regular', $5, NULL, NULL), (5005, 500, 1, 5, 'regular', $4, NULL, NULL)`,
			[]any{*aired(-2), airs, *aired(-9), *aired(-20), *aired(-3)}},
	} {
		if _, err := db.Exec(ctx, sql.q, sql.args...); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := Calendar(ctx, db, "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown token err = %v, want ErrNotFound", err)
	}
	token, err := CalendarToken(ctx, db, profile)
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := CalendarToken(ctx, db, profile); again != token {
		t.Error("asking again should keep the same link")
	}
	feed, err := Calendar(ctx, db, token)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range feed.Events {
		s := fmt.Sprintf("%dd S%dE%d", int(e.Date.Sub(*aired(0)).Hours()/24), e.Season, e.Number)
		if e.At != nil {
			s += fmt.Sprintf(" %s %dm", e.At.UTC().Format("15:04"), e.Minutes)
		}
		if e.TVmaze {
			s += " tvmaze"
		}
		got = append(got, s)
	}
	if want := "2d S1E2 02:00 58m tvmaze, 3d S1E4 tvmaze, 5d S1E1, 9d S1E3 tvmaze, 20d S1E5 tvmaze"; strings.Join(got, ", ") != want {
		t.Errorf("events = %s\n want %s", strings.Join(got, ", "), want)
	}

	upcoming, err := Upcoming(ctx, db, profile)
	if err != nil {
		t.Fatal(err)
	}
	if len(upcoming) == 0 || upcoming[0].Episode.At == nil || !upcoming[0].Episode.At.Equal(airs) {
		t.Errorf("upcoming should carry tvmaze's air time: %+v", upcoming)
	}

	week, err := WeekAhead(ctx, db, profile, time.Now(), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	var numbers []string
	for _, e := range week.Episodes {
		numbers = append(numbers, fmt.Sprintf("S%dE%d", e.Episode.Season, e.Episode.Number))
	}
	if got := strings.Join(numbers, " "); got != "S1E2 S1E4" {
		t.Errorf("week ahead = %q, want S1E2 S1E4, including the episode only tvmaze has dated", got)
	}

	reset, err := ResetCalendarToken(ctx, db, profile)
	if err != nil || reset == token {
		t.Fatalf("reset = %q, %v", reset, err)
	}
	if _, err := Calendar(ctx, db, token); !errors.Is(err, ErrNotFound) {
		t.Errorf("the old link still works after a reset: %v", err)
	}
}
