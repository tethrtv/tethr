package core

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/tethrtv/tethr/internal/dbtest"
)

func TestTraktCollection(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	acct, ann := household(t, db, "ann")
	kid, err := AddProfile(ctx, db, acct, NewProfile{Name: "Ollie", Kind: "kids"})
	if err != nil {
		t.Fatal(err)
	}
	show := IDs{TMDB: 1396}
	matrix := Ref{Kind: "movie", IDs: IDs{TMDB: 603}}
	if _, err := AddToLibrary(ctx, db, ann, "hand", []NewCopy{{Ref: matrix, Media: "dvd"}}); err != nil {
		t.Fatal(err)
	}
	items, err := LookUp(ctx, db, "show", show, true)
	if err != nil || len(items) != 1 {
		t.Fatalf("show = %+v, %v", items, err)
	}
	if err := SaveOutline(ctx, db, items[0].Title.ID, []OutlineEpisode{
		{TMDBID: 11, Season: 1, Number: 1, FirstAired: aired(900)},
		{TMDBID: 12, Season: 1, Number: 2, FirstAired: aired(899)},
		{TMDBID: 21, Season: 2, Number: 1, FirstAired: aired(10)},
		{TMDBID: 22, Season: 2, Number: 2, FirstAired: aired(-10)},
	}); err != nil {
		t.Fatal(err)
	}

	first, err := Collect(ctx, db, ann, []Collected{
		{Ref: inception(), Copy: CopyChanges{Media: "bluray", Resolution: "uhd_4k"}},
		{Ref: Ref{Kind: "show", IDs: show}},
		{Ref: matrix},
		{Ref: Ref{Kind: "show", IDs: IDs{TMDB: 1399}}},
	})
	if err != nil || first.Added.Movies != 1 || first.Added.Episodes != 3 || first.Existing.Movies != 1 || first.Added.Shows != 1 {
		t.Fatalf("collect = %+v, %v", first, err)
	}
	again, err := Collect(ctx, db, ann, []Collected{
		{Ref: inception(), Copy: CopyChanges{Media: "bluray", Resolution: "uhd_4k"}},
		{Ref: Ref{Kind: "season", Show: show, Season: ptr(int32(1))}},
	})
	if err != nil || again.Existing.Movies != 1 || again.Existing.Episodes != 2 || again.Added.Episodes != 0 {
		t.Errorf("collect again = %+v, %v", again, err)
	}
	changed, err := Collect(ctx, db, ann, []Collected{{Ref: inception(), Copy: CopyChanges{Media: "dvd"}}})
	if err != nil || changed.Updated.Movies != 1 {
		t.Errorf("collect with new details = %+v, %v", changed, err)
	}
	if _, err := Collect(ctx, db, kid.ID, []Collected{{Ref: inception()}}); !errors.Is(err, ErrShelvesKids) {
		t.Errorf("a kids profile collecting = %v", err)
	}

	movies, err := Collection(ctx, db, ann, "movie")
	if err != nil || len(movies) != 2 || len(movies[0].Episodes) != 0 {
		t.Fatalf("movies = %+v, %v", movies, err)
	}
	shows, err := Collection(ctx, db, ann, "show")
	if err != nil || len(shows) != 2 {
		t.Fatalf("a show with no episode list should still come back: %+v, %v", shows, err)
	}
	if shows[0].Item.Title.TmdbID == nil || *shows[0].Item.Title.TmdbID != 1396 {
		shows[0], shows[1] = shows[1], shows[0]
	}
	var eps []string
	for _, e := range shows[0].Episodes {
		eps = append(eps, fmt.Sprintf("%dx%d %s", e.Season, e.Number, e.Copy.Media))
	}
	if fmt.Sprint(eps) != "[1x1 digital 1x2 digital 2x1 digital]" {
		t.Errorf("show episodes = %v", eps)
	}

	gone, err := Uncollect(ctx, db, ann, []Ref{inception(), {Kind: "season", Show: show, Season: ptr(int32(2))}, matrix})
	if err != nil || gone.Deleted.Movies != 1 || gone.Deleted.Episodes != 1 || len(gone.NotFound) != 1 {
		t.Errorf("uncollect = %+v, %v", gone, err)
	}
	page, err := Library(ctx, db, ann, LibraryQuery{Kind: "movie"})
	if err != nil || len(page.Entries) != 1 || len(page.Entries[0].Copies) != 1 || page.Entries[0].Copies[0].Source != "hand" {
		t.Errorf("a disc added by hand stays when an app removes it: %+v, %v", page.Entries, err)
	}

	if _, err := AddToLibrary(ctx, db, ann, "import", []NewCopy{{Ref: Ref{Kind: "movie", IDs: IDs{TMDB: 13}}, Media: "dvd"}}); err != nil {
		t.Fatal(err)
	}
	if gone, err := Uncollect(ctx, db, ann, []Ref{{Kind: "movie", IDs: IDs{TMDB: 13}}}); err != nil || gone.Deleted.Movies != 1 {
		t.Errorf("an app removing an imported copy = %+v, %v", gone, err)
	}
	if _, err := AddToLibrary(ctx, db, ann, "app", []NewCopy{{Ref: inception(), Media: "bluray"}, {Ref: inception(), Media: "dvd"}}); err != nil {
		t.Fatal(err)
	}
	if got, err := Collect(ctx, db, ann, []Collected{{Ref: inception(), Copy: CopyChanges{Media: "dvd", Resolution: "sd_480p"}}}); err != nil || got.Updated.Movies != 1 {
		t.Errorf("collecting one of two app copies = %+v, %v", got, err)
	}

	activity, err := LastActivities(ctx, db, kid.ID)
	if err != nil || activity.Marks["movies.collected_at"].IsZero() || activity.Marks["episodes.collected_at"].IsZero() {
		t.Errorf("everyone in the household should be told the collection changed: %+v, %v", activity.Marks, err)
	}
}
