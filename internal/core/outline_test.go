package core

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/tethrtv/tethr/internal/dbtest"
)

func TestRequestOutline(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	_, ann := household(t, db, "ann")
	title := func(kind string, tmdb int64) int64 {
		t.Helper()
		found, err := LookUp(ctx, db, kind, IDs{TMDB: tmdb}, true)
		if err != nil || len(found) != 1 {
			t.Fatal(found, err)
		}
		return found[0].Title.ID
	}
	due := func() []int64 {
		t.Helper()
		rows, err := DueOutlines(ctx, db, 10)
		if err != nil {
			t.Fatal(err)
		}
		ids := []int64{}
		for _, r := range rows {
			ids = append(ids, r.ID)
		}
		return ids
	}
	asked, film := title("show", 1396), title("movie", 949)
	show := Ref{Kind: "show", IDs: IDs{TMDB: 1396}}

	if got := due(); len(got) != 0 {
		t.Fatalf("due before anyone asked = %v", got)
	}
	if err := RequestOutline(ctx, db, show); err != nil {
		t.Fatal(err)
	}
	if got := due(); !slices.Equal(got, []int64{asked}) {
		t.Fatalf("due after asking = %v, want %d", got, asked)
	}
	if err := RequestOutline(ctx, db, Ref{Kind: "show", IDs: IDs{TMDB: 999}}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown show = %v", err)
	}
	if err := RequestOutline(ctx, db, Ref{Kind: "show", IDs: IDs{Tethr: film}}); !errors.Is(err, ErrNotFound) {
		t.Errorf("a film = %v", err)
	}

	one := int32(1)
	watched := Ref{Kind: "episode", Show: IDs{TMDB: 60059}, Season: &one, Number: &one}
	if _, err := AddHistory(ctx, db, Caller{ProfileID: ann}, []Watch{{Ref: watched, At: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	if got := due(); len(got) != 2 || got[1] != asked {
		t.Errorf("a show someone watches should come before one that was only asked about: %v", got)
	}
	if err := RequestOutline(ctx, db, Ref{Kind: "show", IDs: IDs{TMDB: 60059}}); err != nil {
		t.Fatal(err)
	}
	if got := due(); len(got) != 2 || got[1] != asked {
		t.Errorf("a watched show lost its place once someone asked about it: %v", got)
	}

	stamp := func() time.Time {
		t.Helper()
		var at time.Time
		if err := db.QueryRow(ctx, `SELECT outline_requested_at FROM titles WHERE id = $1`, asked).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	first := stamp()
	if err := RequestOutline(ctx, db, show); err != nil {
		t.Fatal(err)
	}
	if again := stamp(); !again.Equal(first) {
		t.Errorf("asking twice in a day wrote twice: %v then %v", first, again)
	}
	if _, err := db.Exec(ctx, `UPDATE titles SET outline_requested_at = now() - interval '2 days' WHERE id = $1`, asked); err != nil {
		t.Fatal(err)
	}
	if err := RequestOutline(ctx, db, show); err != nil {
		t.Fatal(err)
	}
	if later := stamp(); time.Since(later) > time.Hour {
		t.Errorf("asking after two days left the old time: %v", later)
	}

	if _, err := db.Exec(ctx, `UPDATE titles SET merged_into_id = $2 WHERE id = $1`, asked, title("show", 1399)); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(due(), asked) {
		t.Error("a show merged into another should never be fetched")
	}
	if _, err := db.Exec(ctx, `UPDATE titles SET merged_into_id = NULL WHERE id = $1`, asked); err != nil {
		t.Fatal(err)
	}

	past := time.Now().AddDate(-1, 0, 0)
	if err := SaveOutline(ctx, db, asked, []OutlineEpisode{{TMDBID: 1, Season: 1, Number: 1, FirstAired: &past}}); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(due(), asked) {
		t.Error("still due straight after its episode list was saved")
	}

	age := func(requested, refreshed string) {
		t.Helper()
		if _, err := db.Exec(ctx, `UPDATE titles SET outline_requested_at = now() - $2::interval, outline_refreshed_at = now() - $3::interval WHERE id = $1`, asked, requested, refreshed); err != nil {
			t.Fatal(err)
		}
	}
	age("20 days", "40 days")
	if !slices.Contains(due(), asked) {
		t.Error("a show asked about this month should be refreshed like any other")
	}
	age("31 days", "40 days")
	if slices.Contains(due(), asked) {
		t.Error("a show nobody has asked about for a month should be left alone")
	}
	if err := RequestOutline(ctx, db, show); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(due(), asked) {
		t.Error("asking again should bring it back")
	}
}
