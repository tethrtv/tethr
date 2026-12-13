package core

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/tethrtv/tethr/internal/dbtest"
)

func inception() Ref {
	return Ref{Kind: "movie", IDs: IDs{TMDB: 27205, IMDB: "tt1375666"}}
}

func episode(season, number int32) Ref {
	return Ref{Kind: "episode", Show: IDs{TMDB: 1396}, Season: &season, Number: &number}
}

func TestScrobbleRules(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	caller, _, _ := connectedProfile(t, db)

	started, err := ScrobbleStart(ctx, db, caller, Scrobble{Ref: inception(), Progress: 2})
	if err != nil {
		t.Fatal(err)
	}
	movie := started.Item.Title
	if started.Action != "start" || movie.ID != 1 || movie.Slug != "t-1" || movie.Imdb != "tt1375666" {
		t.Errorf("start = %+v", started)
	}

	paused, err := ScrobblePause(ctx, db, caller, Scrobble{Ref: Ref{Kind: "movie", IDs: IDs{IMDB: "tt1375666"}}, Progress: 41.5})
	if err != nil {
		t.Fatal(err)
	}
	if paused.Item.Title.ID != movie.ID || paused.ID != 1 {
		t.Errorf("pause matched another title or didn't count from 1: %+v", paused)
	}
	playback, err := Playback(ctx, db, caller.ProfileID, "", Range{}, Page{Page: 1, Limit: 100})
	if err != nil || len(playback) != 1 || playback[0].Progress != 41.5 {
		t.Fatalf("playback = %+v, %v", playback, err)
	}

	stopped, err := ScrobbleStop(ctx, db, caller, Scrobble{Ref: inception(), Progress: 50})
	if err != nil || stopped.Action != "pause" {
		t.Fatalf("stop under 80%% = %+v, %v", stopped, err)
	}
	if _, err := ScrobbleStop(ctx, db, caller, Scrobble{Ref: inception(), Progress: 0.5}); !errors.Is(err, ErrProgressTooLow) {
		t.Errorf("stop under 1%%: %v", err)
	}

	if _, err := AddToWatchlist(ctx, db, caller.ProfileID, []Listing{{Ref: inception()}}); err != nil {
		t.Fatal(err)
	}
	stopped, err = ScrobbleStop(ctx, db, caller, Scrobble{Ref: inception(), Progress: 91})
	if err != nil || stopped.Action != "scrobble" || stopped.ID != 1 {
		t.Fatalf("stop at 91%% = %+v, %v", stopped, err)
	}
	var already AlreadyScrobbled
	if _, err := ScrobbleStop(ctx, db, caller, Scrobble{Ref: inception(), Progress: 95}); !errors.As(err, &already) {
		t.Errorf("second stop: %v", err)
	}

	if playback, _ := Playback(ctx, db, caller.ProfileID, "", Range{}, Page{Page: 1, Limit: 100}); len(playback) != 0 {
		t.Errorf("playback kept after scrobble: %+v", playback)
	}
	if listed, _ := Watchlist(ctx, db, caller.ProfileID, ""); len(listed) != 0 {
		t.Errorf("watched film stayed on the watchlist: %+v", listed)
	}
	history, total, err := History(ctx, db, caller.ProfileID, HistoryFilter{}, Page{Page: 1, Limit: 10})
	if err != nil || total != 1 || history[0].Action != "scrobble" || history[0].Item.Title.ID != movie.ID {
		t.Fatalf("history = %+v (%d), %v", history, total, err)
	}

	activity, err := LastActivities(ctx, db, caller.ProfileID)
	if err != nil {
		t.Fatal(err)
	}
	for _, area := range []string{"movies.watched_at", "movies.paused_at", "movies.watchlisted_at", "watchlist.updated_at"} {
		if activity.Marks[area].IsZero() {
			t.Errorf("%s not marked", area)
		}
	}
}

func TestEpisodesAreCreatedFromNumbers(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	caller, _, _ := connectedProfile(t, db)

	first, err := ScrobbleStop(ctx, db, caller, Scrobble{Ref: episode(1, 1), Progress: 100})
	if err != nil {
		t.Fatal(err)
	}
	second, err := ScrobbleStop(ctx, db, caller, Scrobble{Ref: episode(1, 2), Progress: 100})
	if err != nil {
		t.Fatal(err)
	}
	if first.Item.Title.ID != second.Item.Title.ID || first.Item.Episode.ID == second.Item.Episode.ID {
		t.Errorf("episodes = %+v, %+v", first.Item, second.Item)
	}
	if first.Item.Title.Kind != "show" || *first.Item.Title.TmdbID != 1396 {
		t.Errorf("show = %+v", first.Item.Title)
	}

	byID := Ref{Kind: "episode", IDs: IDs{Tethr: second.Item.Episode.ID}}
	added, err := AddHistory(ctx, db, caller, []Watch{
		{Ref: byID, At: time.Date(2024, 3, 1, 20, 0, 0, 0, time.UTC)},
		{Ref: byID, At: time.Date(2024, 3, 1, 20, 0, 0, 0, time.UTC)},
		{Ref: Ref{Kind: "episode", IDs: IDs{Tethr: 12345}}, At: time.Now()},
		{Ref: Ref{Kind: "show", IDs: IDs{TMDB: 1396}}, At: time.Now()},
	})
	if err != nil {
		t.Fatal(err)
	}
	if added.Added.Episodes != 1 || len(added.NotFound) != 2 {
		t.Errorf("add history = %+v", added)
	}

	episodes, total, err := History(ctx, db, caller.ProfileID, HistoryFilter{Kind: "episode", ID: second.Item.Episode.ID}, Page{Page: 1, Limit: 10})
	if err != nil || total != 2 || len(episodes) != 2 {
		t.Errorf("history for one episode = %d, %v", total, err)
	}

	season := int32(1)
	removed, err := RemoveHistory(ctx, db, caller.ProfileID, []int64{first.ID, 12345}, []Ref{{Kind: "season", Show: IDs{TMDB: 1396}, Season: &season}})
	if err != nil {
		t.Fatal(err)
	}
	if removed.Deleted.Episodes != 3 || len(removed.NotIDs) != 1 || removed.NotIDs[0] != 12345 {
		t.Errorf("remove = %+v", removed)
	}
}

func TestWatchlist(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	caller, _, _ := connectedProfile(t, db)

	shows, err := LookUp(ctx, db, "show", IDs{TMDB: 1396}, true)
	if err != nil || len(shows) != 1 {
		t.Fatalf("look up = %+v, %v", shows, err)
	}
	slug := shows[0].Title.Slug
	result, err := AddToWatchlist(ctx, db, caller.ProfileID, []Listing{
		{Ref: Ref{Kind: "show", IDs: IDs{Slug: slug}}},
		{Ref: inception()},
		{Ref: Ref{Kind: "movie", IDs: IDs{Slug: "not-a-film"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Added.Shows != 1 || result.Added.Movies != 1 || len(result.NotFound) != 1 || result.Listed != 2 {
		t.Errorf("add = %+v", result)
	}
	again, err := AddToWatchlist(ctx, db, caller.ProfileID, []Listing{{Ref: inception()}})
	if err != nil || again.Existing.Movies != 1 || again.Added.Movies != 0 {
		t.Errorf("adding twice = %+v, %v", again, err)
	}

	listed, err := Watchlist(ctx, db, caller.ProfileID, "")
	if err != nil || len(listed) != 2 || listed[0].Rank != 1 || listed[0].Item.Kind() != "show" {
		t.Fatalf("watchlist = %+v, %v", listed, err)
	}
	if movies, _ := Watchlist(ctx, db, caller.ProfileID, "movie"); len(movies) != 1 {
		t.Errorf("movies = %+v", movies)
	}

	removed, err := RemoveFromWatchlist(ctx, db, caller.ProfileID, []Ref{{Kind: "show", IDs: IDs{Slug: slug}}})
	if err != nil || removed.Deleted.Shows != 1 || removed.Listed != 1 {
		t.Errorf("remove = %+v, %v", removed, err)
	}

	if found, _ := LookUp(ctx, db, "", IDs{TMDB: 1396}, true); len(found) != 1 || found[0].Title.Kind != "show" {
		t.Errorf("untyped look up = %+v", found)
	}
	if found, _ := LookUp(ctx, db, "", IDs{TMDB: 99999}, true); len(found) != 0 {
		t.Errorf("untyped look up created a title: %+v", found)
	}
}

func TestClientEpisodeIDsDontBlockOutlines(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	caller, _, _ := connectedProfile(t, db)

	season, number := int32(99), int32(1)
	squat := Ref{Kind: "episode", IDs: IDs{TMDB: 62085}, Show: IDs{TMDB: 900001}, Season: &season, Number: &number}
	if _, err := AddHistory(ctx, db, caller, []Watch{{Ref: squat, At: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	other, err := LookUp(ctx, db, "show", IDs{TMDB: 900002}, true)
	if err != nil || len(other) != 1 {
		t.Fatalf("look up = %+v, %v", other, err)
	}
	if _, err := db.Exec(ctx, "INSERT INTO episodes (show_id, season_number, episode_number, tmdb_episode_id) VALUES ($1, 1, 1, 62086)", other[0].Title.ID); err != nil {
		t.Fatal(err)
	}

	shows, err := LookUp(ctx, db, "show", IDs{TMDB: 1396}, true)
	if err != nil || len(shows) != 1 {
		t.Fatalf("look up = %+v, %v", shows, err)
	}
	aired := time.Date(2008, 1, 20, 0, 0, 0, 0, time.UTC)
	if err := SaveOutline(ctx, db, shows[0].Title.ID, []OutlineEpisode{
		{TMDBID: 62085, Season: 1, Number: 1, FirstAired: &aired},
		{TMDBID: 62086, Season: 1, Number: 2, FirstAired: &aired},
	}); err != nil {
		t.Fatalf("outline for the real show: %v", err)
	}
	var owners []int64
	rows, err := db.Query(ctx, "SELECT show_id FROM episodes WHERE tmdb_episode_id IN (62085, 62086)")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		owners = append(owners, id)
	}
	if len(owners) != 2 || owners[0] != shows[0].Title.ID || owners[1] != shows[0].Title.ID {
		t.Errorf("episode ids belong to shows %v, want both on %d", owners, shows[0].Title.ID)
	}
}

func TestWatchlistKeepsListIDs(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	caller, _, _ := connectedProfile(t, db)

	if _, err := Watchlist(ctx, db, caller.ProfileID, ""); err != nil {
		t.Fatal(err)
	}
	var before int64
	if err := db.QueryRow(ctx, "SELECT last_value FROM lists_id_seq").Scan(&before); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		if _, err := Watchlist(ctx, db, caller.ProfileID, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := AddHistory(ctx, db, caller, []Watch{{Ref: inception(), At: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	var after int64
	if err := db.QueryRow(ctx, "SELECT last_value FROM lists_id_seq").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Errorf("reading the watchlist and adding a play moved lists_id_seq from %d to %d", before, after)
	}
}

func TestDroppedStops(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	caller, _, _ := connectedProfile(t, db)
	length := 2700.0
	start := func(number int32, progress float64) {
		t.Helper()
		if _, err := ScrobbleStart(ctx, db, caller, Scrobble{Ref: episode(3, number), Progress: progress, Duration: &length}); err != nil {
			t.Fatal(err)
		}
	}
	rewind := func(by string) {
		t.Helper()
		if _, err := db.Exec(ctx, `UPDATE watching SET started_at = started_at - $1::interval, expires_at = expires_at - $1::interval`, by); err != nil {
			t.Fatal(err)
		}
	}
	plays := func() []Entry {
		t.Helper()
		history, _, err := History(ctx, db, caller.ProfileID, HistoryFilter{}, Page{Page: 1, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		return history
	}

	start(8, 0)
	if _, err := ScrobblePause(ctx, db, caller, Scrobble{Ref: episode(3, 8), Progress: 56, Duration: &length}); err != nil {
		t.Fatal(err)
	}
	start(8, 56)
	rewind("20 minutes")
	start(9, 0)
	got := plays()
	if len(got) != 1 || got[0].Item.Episode == nil || got[0].Item.Episode.Number != 8 || got[0].Action != "scrobble" {
		t.Fatalf("plays after moving on = %+v", got)
	}
	if playback, _ := Playback(ctx, db, caller.ProfileID, "", Range{}, Page{Page: 1, Limit: 10}); len(playback) != 0 {
		t.Errorf("paused point kept = %+v", playback)
	}

	start(10, 0)
	if got := plays(); len(got) != 1 {
		t.Errorf("counted an episode left after a minute: %+v", got)
	}

	rewind("3 hours")
	start(11, 0)
	if got := plays(); len(got) != 1 {
		t.Errorf("counted an episode started hours ago: %+v", got)
	}

	rewind("40 minutes")
	start(11, 0)
	if got := plays(); len(got) != 1 {
		t.Errorf("counted an episode started again: %+v", got)
	}

	rewind("60 minutes")
	start(12, 0)
	if got := plays(); len(got) != 2 {
		t.Fatalf("plays after the last one ran out = %+v", got)
	}
	_, err := ScrobbleStop(ctx, db, caller, Scrobble{Ref: episode(3, 11), Progress: 100})
	if _, ok := errors.AsType[AlreadyScrobbled](err); !ok {
		t.Errorf("late stop = %v", err)
	}
	if got := plays(); len(got) != 2 {
		t.Errorf("late stop counted again: %+v", got)
	}
}

func TestMadeUpEpisodeNumbers(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	caller, _, _ := connectedProfile(t, db)
	when := time.Date(2024, 1, 1, 20, 0, 0, 0, time.UTC)
	result, err := AddHistory(ctx, db, caller, []Watch{
		{Ref: episode(0, 1), At: when},
		{Ref: episode(3000, 100000), At: when},
		{Ref: episode(3001, 1), At: when},
		{Ref: episode(1, 100001), At: when},
		{Ref: episode(-1, 1), At: when},
		{Ref: episode(1, -1), At: when},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Added.Episodes != 2 || len(result.NotFound) != 4 {
		t.Errorf("added %+v, not found %+v", result.Added, result.NotFound)
	}
	season := int32(5000)
	rated, err := Rate(ctx, db, caller.ProfileID, []Rating{{Ref: Ref{Kind: "season", Show: IDs{TMDB: 1396}, Season: &season}, Rating: 8}})
	if err != nil || len(rated.NotFound) != 1 {
		t.Errorf("a made-up season = %+v, %v", rated, err)
	}
}

func TestWatchDates(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	caller, _, _ := connectedProfile(t, db)

	films, err := LookUp(ctx, db, "movie", IDs{TMDB: 27205}, true)
	if err != nil || len(films) != 1 {
		t.Fatalf("look up = %+v, %v", films, err)
	}
	if _, err := db.Exec(ctx, "UPDATE titles SET released = '2010-07-08' WHERE id = $1", films[0].Title.ID); err != nil {
		t.Fatal(err)
	}
	undated := Ref{Kind: "movie", IDs: IDs{TMDB: 157336}}
	shows, err := LookUp(ctx, db, "show", IDs{TMDB: 1396}, true)
	if err != nil || len(shows) != 1 {
		t.Fatalf("look up = %+v, %v", shows, err)
	}
	aired := time.Date(2008, 1, 20, 0, 0, 0, 0, time.UTC)
	if err := SaveOutline(ctx, db, shows[0].Title.ID, []OutlineEpisode{
		{TMDBID: 62085, Season: 1, Number: 1, FirstAired: &aired},
		{TMDBID: 62086, Season: 1, Number: 2},
	}); err != nil {
		t.Fatal(err)
	}

	evening := time.Date(2024, 3, 1, 22, 30, 0, 0, time.UTC)
	result, err := AddHistory(ctx, db, caller, []Watch{
		{Ref: inception(), Released: true},
		{Ref: undated, Released: true},
		{Ref: episode(1, 1), Released: true, At: evening},
		{Ref: episode(1, 2), Released: true},
		{Ref: inception(), At: evening, Precision: "day"},
		{Ref: inception(), At: evening, Precision: "none"},
		{Ref: inception(), At: evening},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.IDs) != 7 {
		t.Fatalf("added ids = %v, want 7", result.IDs)
	}

	entries, _, err := History(ctx, db, caller.ProfileID, HistoryFilter{}, Page{Page: 1, Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	got := map[int64]Entry{}
	for _, e := range entries {
		got[e.ID] = e
	}
	want := []struct {
		at        time.Time
		precision string
	}{
		{time.Date(2010, 7, 8, 12, 0, 0, 0, time.UTC), "day"},
		{UnknownDate, "none"},
		{aired.Add(12 * time.Hour), "day"},
		{UnknownDate, "none"},
		{time.Date(2024, 3, 1, 12, 0, 0, 0, time.UTC), "day"},
		{UnknownDate, "none"},
		{evening, "time"},
	}
	for i, w := range want {
		e, ok := got[result.IDs[i]]
		if !ok || !e.At.Equal(w.at) || e.Precision != w.precision {
			t.Errorf("watch %d = %v %q, want %v %q", i, e.At, e.Precision, w.at, w.precision)
		}
	}

	again, err := AddHistory(ctx, db, caller, []Watch{{Ref: inception(), Released: true}})
	if err != nil || again.Added.Movies != 0 || len(again.IDs) != 0 {
		t.Errorf("logging the release date twice = %+v, %v", again, err)
	}
}

func TestOnePlayFromTwoApps(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	caller, _, _ := connectedProfile(t, db)
	plays := func() int {
		t.Helper()
		_, total, err := History(ctx, db, caller.ProfileID, HistoryFilter{}, Page{Page: 1, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		return int(total)
	}

	if _, err := ScrobbleStop(ctx, db, caller, Scrobble{Ref: inception(), Progress: 97}); err != nil {
		t.Fatal(err)
	}
	ticked, err := AddHistory(ctx, db, caller, []Watch{{Ref: inception(), At: time.Now()}})
	if err != nil || ticked.Added.Movies != 0 || ticked.Existing.Movies != 1 {
		t.Errorf("a tick-off right after a scrobble = %+v, %v", ticked, err)
	}

	matrix := Ref{Kind: "movie", IDs: IDs{TMDB: 603}}
	if _, err := AddHistory(ctx, db, caller, []Watch{{Ref: matrix, At: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	if _, err := ScrobbleStop(ctx, db, caller, Scrobble{Ref: matrix, Progress: 97}); !errors.As(err, new(AlreadyScrobbled)) {
		t.Errorf("a scrobble right after a tick-off = %v", err)
	}
	if got := plays(); got != 2 {
		t.Errorf("plays = %d, want one each", got)
	}

	if added, err := AddHistory(ctx, db, caller, []Watch{{Ref: inception(), At: time.Now().Add(-48 * time.Hour)}}); err != nil || added.Added.Movies != 1 {
		t.Errorf("an older play of the same film = %+v, %v", added, err)
	}
	interstellar := Ref{Kind: "movie", IDs: IDs{TMDB: 157336}}
	if _, err := AddHistory(ctx, db, caller, []Watch{{Ref: interstellar, At: time.Now().Add(-48 * time.Hour)}}); err != nil {
		t.Fatal(err)
	}
	if got, err := ScrobbleStop(ctx, db, caller, Scrobble{Ref: interstellar, Progress: 97}); err != nil || got.Action != "scrobble" {
		t.Errorf("watching it again after logging an older play = %+v, %v", got, err)
	}
}

func TestOnePlayWhenTwoAppsReportAtOnce(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	caller, _, _ := connectedProfile(t, db)
	for id := range int64(20) {
		film := Ref{Kind: "movie", IDs: IDs{TMDB: 9000 + id}}
		if _, err := LookUp(ctx, db, "movie", film.IDs, true); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		wg.Go(func() { _, _ = ScrobbleStop(ctx, db, caller, Scrobble{Ref: film, Progress: 97}) })
		wg.Go(func() { _, _ = AddHistory(ctx, db, caller, []Watch{{Ref: film, At: time.Now()}}) })
		wg.Wait()
	}
	if _, total, err := History(ctx, db, caller.ProfileID, HistoryFilter{}, Page{Page: 1, Limit: 20}); err != nil || total != 20 {
		t.Errorf("plays = %d, %v, want one per film", total, err)
	}

	passedOn := Ref{Kind: "movie", IDs: IDs{TMDB: 9999}}
	items, err := LookUp(ctx, db, "movie", passedOn.IDs, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO watch_events (profile_id, title_id, watched_at, action) VALUES ($1, $2, now() - interval '2 days', 'scrobble')`, caller.ProfileID, items[0].Title.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := ScrobbleStop(ctx, db, caller, Scrobble{Ref: passedOn, Progress: 97}); err != nil || got.Action != "scrobble" {
		t.Errorf("an old play passed on just now shouldn't block a new one = %+v, %v", got, err)
	}
}

func TestWholeShowsAndSeasonsInHistory(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	caller, _, _ := connectedProfile(t, db)
	show, err := LookUp(ctx, db, "show", IDs{TMDB: 1396}, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveOutline(ctx, db, show[0].Title.ID, []OutlineEpisode{
		{TMDBID: 100, Season: 0, Number: 1, FirstAired: aired(90)},
		{TMDBID: 101, Season: 1, Number: 1, FirstAired: aired(80)},
		{TMDBID: 102, Season: 1, Number: 2, FirstAired: aired(70)},
		{TMDBID: 201, Season: 2, Number: 1, FirstAired: aired(10)},
		{TMDBID: 202, Season: 2, Number: 2, FirstAired: aired(-7)},
		{TMDBID: 203, Season: 2, Number: 3},
	}); err != nil {
		t.Fatal(err)
	}
	played := func() []string {
		t.Helper()
		entries, _, err := History(ctx, db, caller.ProfileID, HistoryFilter{}, Page{Page: 1, Limit: 50})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range entries {
			out = append(out, fmt.Sprintf("%dx%d", e.Item.Episode.SeasonNumber, e.Item.Episode.EpisodeNumber))
		}
		slices.Sort(out)
		return out
	}

	one := int32(1)
	got, err := AddHistory(ctx, db, caller, []Watch{{Ref: Ref{Kind: "season", Show: IDs{TMDB: 1396}, Season: &one}, At: time.Now().Add(-time.Hour)}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Added.Episodes != 2 || len(got.NotFound) != 0 {
		t.Errorf("season 1 = %+v, want 2 episodes added", got)
	}
	if p := played(); !slices.Equal(p, []string{"1x1", "1x2"}) {
		t.Errorf("after season 1, history = %v", p)
	}

	got, err = AddHistory(ctx, db, caller, []Watch{{Ref: Ref{Kind: "show", IDs: IDs{TMDB: 1396}}, At: time.Now()}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Added.Episodes != 3 || len(got.NotFound) != 0 {
		t.Errorf("whole show = %+v, want 3 episodes added (aired, no specials)", got)
	}
	if p := played(); !slices.Equal(p, []string{"1x1", "1x1", "1x2", "1x2", "2x1"}) {
		t.Errorf("after the whole show, history = %v", p)
	}

	for range 2 {
		got, err = AddHistory(ctx, db, caller, []Watch{{Ref: Ref{Kind: "show", IDs: IDs{TMDB: 1396}}, Released: true}})
		if err != nil {
			t.Fatal(err)
		}
	}
	if got.Added.Episodes != 0 || got.Existing.Episodes != 3 {
		t.Errorf("the whole show on release dates a second time = %+v, want 3 already there", got)
	}

	nine := int32(9)
	got, err = AddHistory(ctx, db, caller, []Watch{
		{Ref: Ref{Kind: "season", Show: IDs{TMDB: 1396}, Season: &nine}, At: time.Now()},
		{Ref: Ref{Kind: "show", IDs: IDs{TMDB: 99999}}, At: time.Now()},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Added.Episodes != 0 || len(got.NotFound) != 2 {
		t.Errorf("unknown season and show = %+v, want both not found", got)
	}
}

func TestNowWatchingUsesTheRuntime(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	caller, _, _ := connectedProfile(t, db)
	expiresIn := func(ref Ref, duration *float64) time.Duration {
		t.Helper()
		if _, err := ScrobbleStart(ctx, db, caller, Scrobble{Ref: ref, Duration: duration}); err != nil {
			t.Fatal(err)
		}
		var expires time.Time
		if err := db.QueryRow(ctx, "SELECT expires_at FROM watching WHERE profile_id = $1", caller.ProfileID).Scan(&expires); err != nil {
			t.Fatal(err)
		}
		return time.Until(expires).Round(time.Minute)
	}
	if got := expiresIn(episode(1, 1), nil); got != 90*time.Minute {
		t.Errorf("an episode with no runtime known = %v, want 90m", got)
	}
	if _, err := db.Exec(ctx, "UPDATE titles SET runtime_minutes = 45 WHERE tmdb_id = 1396 AND kind = 'show'"); err != nil {
		t.Fatal(err)
	}
	if got := expiresIn(episode(1, 2), nil); got != 45*time.Minute {
		t.Errorf("an episode of a 45 minute show = %v, want 45m", got)
	}
	if got := expiresIn(episode(1, 3), ptr(1500.0)); got != 25*time.Minute {
		t.Errorf("the player's own duration = %v, want 25m", got)
	}
	if _, err := LookUp(ctx, db, "movie", inception().IDs, true); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "UPDATE titles SET runtime_minutes = 148 WHERE tmdb_id = 27205 AND kind = 'movie'"); err != nil {
		t.Fatal(err)
	}
	if got := expiresIn(inception(), nil); got != 148*time.Minute {
		t.Errorf("a 148 minute film = %v, want 148m", got)
	}
}
