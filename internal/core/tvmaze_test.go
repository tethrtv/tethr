package core

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/tethrtv/tethr/internal/dbtest"
)

func TestTVmazeLookups(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	create := func(kind string, ids IDs) int64 {
		t.Helper()
		items, err := LookUp(ctx, db, kind, ids, true)
		if err != nil || len(items) != 1 {
			t.Fatalf("look up %+v = %+v, %v", ids, items, err)
		}
		return items[0].Title.ID
	}
	byTVDB := create("show", IDs{TMDB: 1396, TVDB: 81189})
	byIMDb := create("show", IDs{TMDB: 1399, IMDB: "tt0944947"})
	linked := create("show", IDs{TMDB: 1400, TVDB: 79168})
	create("show", IDs{TMDB: 1401})
	create("movie", IDs{TMDB: 603, TVDB: 5})
	if _, err := SaveWikidata(ctx, db, linked, "show", WikidataTitle{QID: "Q1", Name: "Linked", IDs: map[string][]string{"tvmaze": {"169"}}}); err != nil {
		t.Fatal(err)
	}

	due := func() []int64 {
		t.Helper()
		got, err := DueTVmazeLookups(ctx, db, 10)
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for _, l := range got {
			ids = append(ids, l.TitleID)
		}
		slices.Sort(ids)
		return ids
	}
	if got := due(); fmt.Sprint(got) != fmt.Sprint([]int64{byTVDB, byIMDb}) {
		t.Fatalf("due = %v, want the two shows with a TVDB or IMDb ID and no TVmaze ID", got)
	}

	if added, err := SaveTVmazeLookup(ctx, db, byTVDB, 169); err != nil || added {
		t.Errorf("an ID another show holds should not be added: %v, %v", added, err)
	}
	if added, err := SaveTVmazeLookup(ctx, db, byTVDB, 170); err != nil || !added {
		t.Errorf("lookup = %v, %v, want it added", added, err)
	}
	if _, err := SaveTVmazeLookup(ctx, db, byIMDb, 0); err != nil {
		t.Fatal(err)
	}
	if got := due(); len(got) != 0 {
		t.Errorf("due = %v, want nothing after looking both up", got)
	}
	if _, err := db.Exec(ctx, `UPDATE tvmaze_lookups SET looked_up_at = now() - interval '31 days' WHERE title_id = $1`, byIMDb); err != nil {
		t.Fatal(err)
	}
	if got := due(); fmt.Sprint(got) != fmt.Sprint([]int64{byIMDb}) {
		t.Errorf("due = %v, want a miss tried again after a month", got)
	}

	source := func(id int64) string {
		t.Helper()
		var s string
		if err := db.QueryRow(ctx, `SELECT coalesce(min(value || ' ' || source), '') FROM external_ids WHERE title_id = $1 AND provider = 'tvmaze'`, id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if got := source(byTVDB); got != "170 tvmaze" {
		t.Errorf("tvmaze ID = %q, want 170 from tvmaze", got)
	}
	if _, err := SaveWikidata(ctx, db, byTVDB, "show", WikidataTitle{QID: "Q2", Name: "Found", IDs: map[string][]string{"tvdb": {"81189"}}}); err != nil {
		t.Fatal(err)
	}
	if got := source(byTVDB); got != "170 tvmaze" {
		t.Errorf("tvmaze ID after a wikidata refresh = %q, want it kept", got)
	}
	if _, err := SaveWikidata(ctx, db, byTVDB, "show", WikidataTitle{QID: "Q2", Name: "Found", IDs: map[string][]string{"tvmaze": {"171"}}}); err != nil {
		t.Fatal(err)
	}
	if got := source(byTVDB); got != "171 wikidata" {
		t.Errorf("tvmaze ID = %q, want wikidata's to replace a looked-up one", got)
	}
	if _, err := SaveTVmazeLookup(ctx, db, byIMDb, 172); err != nil {
		t.Fatal(err)
	}
	conflicts, err := SaveWikidata(ctx, db, linked, "show", WikidataTitle{QID: "Q1", Name: "Linked", IDs: map[string][]string{"tvmaze": {"172"}}})
	if err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprint([]IDConflict{{Provider: "tvmaze", Value: "172", Other: byIMDb, Outcome: "took from a tvmaze lookup"}}); fmt.Sprint(conflicts) != want {
		t.Errorf("conflicts = %v, want %v", conflicts, want)
	}
}

func TestTVmazeEpisodes(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	for i, maze := range []string{"169", "170"} {
		items, err := LookUp(ctx, db, "show", IDs{TMDB: int64(1396 + i)}, true)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := SaveWikidata(ctx, db, items[0].Title.ID, "show", WikidataTitle{QID: fmt.Sprintf("Q%d", i+1), Name: maze, IDs: map[string][]string{"tvmaze": {maze}}}); err != nil {
			t.Fatal(err)
		}
	}

	due := func(updates map[int32]int64) string {
		t.Helper()
		got, err := DueTVmazeShows(ctx, db, updates, 10)
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(got)
	}
	if got := due(map[int32]int64{169: 100, 170: 200, 999: 5}); got != "[{169 100} {170 200}]" {
		t.Errorf("due = %s, want both linked shows and nothing else", got)
	}

	day := time.Date(2026, 3, 4, 0, 0, 0, 0, time.UTC)
	at := time.Date(2026, 3, 5, 2, 0, 0, 0, time.UTC)
	one, two := int32(1), int32(2)
	save := func(show TVmazeShow, eps ...TVmazeEpisode) {
		t.Helper()
		if err := SaveTVmazeEpisodes(ctx, db, show, eps); err != nil {
			t.Fatal(err)
		}
	}
	held := func(show int32) string {
		t.Helper()
		var s string
		if err := db.QueryRow(ctx, `SELECT coalesce(string_agg(id || ':' || season || 'x' || coalesce(number::text, '-') || ' ' || coalesce(airdate::text, '?') || ' ' || coalesce(to_char(airs_at AT TIME ZONE 'UTC', 'HH24:MI'), '?'), ', ' ORDER BY id), '')
			FROM tvmaze_episodes WHERE show_id = $1`, show).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	save(TVmazeShow{169, 100},
		TVmazeEpisode{ID: 1, Season: 1, Number: &one, Kind: "regular", AirDate: &day, AirsAt: &at},
		TVmazeEpisode{ID: 2, Season: 1, Number: &two, Kind: "regular", AirDate: &day},
		TVmazeEpisode{ID: 3, Season: 1, Kind: "significant_special"},
		TVmazeEpisode{ID: 3, Season: 1, Kind: "significant_special"},
	)
	if got := held(169); got != "1:1x1 2026-03-04 02:00, 2:1x2 2026-03-04 ?, 3:1x- ? ?" {
		t.Errorf("stored = %q", got)
	}
	if got := due(map[int32]int64{169: 100, 170: 200}); got != "[{170 200}]" {
		t.Errorf("due = %s, want only the show not fetched yet", got)
	}
	if got := due(map[int32]int64{169: 101, 170: 200}); got != "[{169 101} {170 200}]" {
		t.Errorf("due = %s, want a changed show first", got)
	}

	save(TVmazeShow{169, 101}, TVmazeEpisode{ID: 1, Season: 1, Number: &one, Kind: "regular"}, TVmazeEpisode{ID: 4, Season: 2, Number: &one, Kind: "regular"})
	if got := held(169); got != "1:1x1 ? ?, 4:2x1 ? ?" {
		t.Errorf("after a refresh = %q, want removed episodes gone and the rest replaced", got)
	}
	save(TVmazeShow{170, 200}, TVmazeEpisode{ID: 4, Season: 1, Number: &one, Kind: "regular"})
	if got := held(170); got != "4:1x1 ? ?" {
		t.Errorf("an episode TVmaze moved to another show = %q", got)
	}
	save(TVmazeShow{169, 102})
	if got := held(169); got != "" {
		t.Errorf("a show saved with no episodes kept some: %q", got)
	}
}
