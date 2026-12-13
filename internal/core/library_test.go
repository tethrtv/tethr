package core

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/tethrtv/tethr/internal/dbtest"
)

func TestLibrary(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	acct, ann := household(t, db, "ann")
	sam, err := AddProfile(ctx, db, acct, NewProfile{Name: "Sam", Kind: "person"})
	if err != nil {
		t.Fatal(err)
	}
	kid, err := AddProfile(ctx, db, acct, NewProfile{Name: "Ollie", Kind: "kids"})
	if err != nil {
		t.Fatal(err)
	}
	_, stranger := household(t, db, "bob")

	paris := catalogueTitle(t, db, "movie", WikidataTitle{QID: "Q1", Name: "Paris, Texas", Year: 1984, Sitelinks: 50})
	thing := catalogueTitle(t, db, "movie", WikidataTitle{QID: "Q2", Name: "The Thing", Year: 1982, Sitelinks: 60})
	adult := catalogueTitle(t, db, "movie", WikidataTitle{QID: "Q3", Name: "Night Moves", Year: 1999, Sitelinks: 5})
	peaks := catalogueTitle(t, db, "show", WikidataTitle{QID: "Q4", Name: "Twin Peaks", Year: 1990, Sitelinks: 80})
	if _, err := db.Exec(ctx, fmt.Sprintf("UPDATE titles SET adult = true WHERE id = %d", adult)); err != nil {
		t.Fatal(err)
	}
	if err := SaveOutline(ctx, db, peaks, []OutlineEpisode{
		{TMDBID: 11, Season: 1, Number: 1, FirstAired: aired(900)},
		{TMDBID: 12, Season: 1, Number: 2, FirstAired: aired(899)},
		{TMDBID: 21, Season: 2, Number: 1, FirstAired: aired(800)},
		{TMDBID: 22, Season: 2, Number: 2, FirstAired: aired(799)},
		{TMDBID: 31, Season: 3, Number: 1, FirstAired: aired(10)},
	}); err != nil {
		t.Fatal(err)
	}
	film := func(id int64) Ref { return Ref{Kind: "movie", IDs: IDs{Tethr: id}} }
	show := IDs{Tethr: peaks}

	result, err := AddToLibrary(ctx, db, ann, "hand", []NewCopy{
		{Ref: film(paris), Media: "dvd"},
		{Ref: film(paris), Media: "digital", Resolution: "hd_1080p"},
		{Ref: film(thing), Media: "bluray", Resolution: "uhd_4k", HDR: "dolby_vision", Audio: "dolby_atmos"},
		{Ref: film(adult), Media: "vhs"},
		{Ref: Ref{Kind: "season", Show: show, Season: ptr(int32(1))}, Media: "dvd"},
		{Ref: Ref{Kind: "episode", Show: show, Season: ptr(int32(2)), Number: ptr(int32(1))}, Media: "digital"},
		{Ref: film(paris), Media: "dvd"},
		{Ref: Ref{Kind: "movie"}, Media: "dvd"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Added.Movies != 4 || result.Added.Seasons != 1 || result.Added.Episodes != 1 || result.Existing.Movies != 1 || len(result.NotFound) != 1 {
		t.Errorf("add = %+v", result)
	}
	if _, err := AddToLibrary(ctx, db, ann, "hand", []NewCopy{{Ref: film(paris), Media: "laser"}}); !errors.Is(err, ErrBadCopy) {
		t.Errorf("a made-up format = %v", err)
	}
	if _, err := AddToLibrary(ctx, db, ann, "hand", []NewCopy{{Ref: film(paris), Media: "dvd", Resolution: "8k"}}); !errors.Is(err, ErrBadCopy) {
		t.Errorf("a made-up resolution = %v", err)
	}

	if again, err := AddToLibrary(ctx, db, ann, "app", []NewCopy{{Ref: film(paris), Media: "digital", Resolution: "uhd_4k"}}); err != nil || again.Added.Movies != 1 {
		t.Errorf("an app's copy sits beside one added by hand: %+v, %v", again, err)
	}
	if better, err := AddToLibrary(ctx, db, ann, "app", []NewCopy{{Ref: film(paris), Media: "digital", Resolution: "uhd_4k", HDR: "hdr10"}}); err != nil || better.Existing.Movies != 1 {
		t.Errorf("re-adding with better quality = %+v, %v", better, err)
	}
	if _, err := db.Exec(ctx, "DELETE FROM library_copies WHERE source = 'app' AND hdr = 'hdr10'"); err != nil {
		t.Fatal(err)
	}
	if _, err := AddToLibrary(ctx, db, kid.ID, "hand", []NewCopy{{Ref: film(paris), Media: "vhs"}}); !errors.Is(err, ErrShelvesKids) {
		t.Errorf("a kids profile adding = %v", err)
	}

	page, err := Library(ctx, db, ann, LibraryQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 4 || len(page.Entries) != 4 || page.UHD != 1 || page.Tape != 1 {
		t.Fatalf("library = %+v", page)
	}
	byID := map[int64]LibraryEntry{}
	for _, e := range page.Entries {
		byID[e.Item.Title.ID] = e
	}
	if e := byID[paris]; len(e.Copies) != 2 || e.Copies[0].Media != "dvd" || e.Copies[1].Media != "digital" || deref(e.Copies[1].Resolution) != "hd_1080p" {
		t.Errorf("paris = %+v", e)
	}
	peaksSeasons := fmt.Sprint(byID[peaks].Seasons)
	if peaksSeasons != "[{1 true 2 2} {2 false 1 2} {3 false 0 1}]" {
		t.Errorf("twin peaks seasons = %s", peaksSeasons)
	}
	if kids, err := Library(ctx, db, kid.ID, LibraryQuery{}); err != nil || kids.Total != 3 {
		t.Errorf("a kids profile sees %d, %v", kids.Total, err)
	}
	if theirs, err := Library(ctx, db, sam.ID, LibraryQuery{}); err != nil || theirs.Total != 4 {
		t.Errorf("the household shares one library: %d, %v", theirs.Total, err)
	}
	if outside, err := Library(ctx, db, stranger, LibraryQuery{}); err != nil || outside.Total != 0 {
		t.Errorf("another household sees %d, %v", outside.Total, err)
	}

	count := func(viewer int64, q LibraryQuery) []int64 {
		t.Helper()
		page, err := Library(ctx, db, viewer, q)
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for _, e := range page.Entries {
			ids = append(ids, e.Item.Title.ID)
		}
		return ids
	}
	if got := count(ann, LibraryQuery{Media: "uhd"}); fmt.Sprint(got) != fmt.Sprint([]int64{thing}) {
		t.Errorf("4K = %v", got)
	}
	if got := count(ann, LibraryQuery{Media: "dvd", Kind: "show"}); fmt.Sprint(got) != fmt.Sprint([]int64{peaks}) {
		t.Errorf("shows on DVD = %v", got)
	}
	if got := count(ann, LibraryQuery{TitleID: peaks}); fmt.Sprint(got) != fmt.Sprint([]int64{peaks}) {
		t.Errorf("one title = %v", got)
	}
	if got := count(ann, LibraryQuery{Words: "texas"}); fmt.Sprint(got) != fmt.Sprint([]int64{paris}) {
		t.Errorf("search = %v", got)
	}
	if got := count(ann, LibraryQuery{Letter: "T", Sort: "title"}); fmt.Sprint(got) != fmt.Sprint([]int64{thing, peaks}) {
		t.Errorf("letter T, leaving out The = %v", got)
	}
	if got := count(ann, LibraryQuery{Sort: "year", Order: "asc"}); fmt.Sprint(got) != fmt.Sprint([]int64{thing, paris, peaks, adult}) {
		t.Errorf("oldest first = %v", got)
	}
	if got := count(ann, LibraryQuery{Sort: "title", Order: "desc"}); fmt.Sprint(got) != fmt.Sprint([]int64{peaks, thing, paris, adult}) {
		t.Errorf("Z to A = %v", got)
	}
	if got := count(ann, LibraryQuery{Sort: "title", Limit: 2, Page: 2}); fmt.Sprint(got) != fmt.Sprint([]int64{thing, peaks}) {
		t.Errorf("second page by title = %v", got)
	}

	if _, err := AddHistory(ctx, db, Caller{ProfileID: ann}, []Watch{{Ref: film(paris), At: *aired(3)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := ScrobblePause(ctx, db, Caller{ProfileID: ann}, Scrobble{Ref: Ref{Kind: "episode", Show: show, Season: ptr(int32(1)), Number: ptr(int32(2))}, Progress: 40}); err != nil {
		t.Fatal(err)
	}
	if _, err := Rate(ctx, db, ann, []Rating{{Ref: film(thing), Rating: 9}}); err != nil {
		t.Fatal(err)
	}
	if got := count(ann, LibraryQuery{Shelf: "unwatched"}); fmt.Sprint(got) != fmt.Sprint([]int64{adult, thing}) {
		t.Errorf("unwatched = %v", got)
	}
	if got := count(sam.ID, LibraryQuery{Shelf: "unwatched"}); len(got) != 4 {
		t.Errorf("someone else's plays don't count: %v", got)
	}
	if got := count(ann, LibraryQuery{Shelf: "rewind"}); fmt.Sprint(got) != fmt.Sprint([]int64{peaks}) {
		t.Errorf("rewind = %v", got)
	}
	if got := count(ann, LibraryQuery{Shelf: "picks"}); fmt.Sprint(got) != fmt.Sprint([]int64{thing}) {
		t.Errorf("picks = %v", got)
	}
	watched, err := Library(ctx, db, ann, LibraryQuery{Words: "paris"})
	if err != nil || len(watched.Entries) != 1 {
		t.Fatalf("paris = %+v, %v", watched, err)
	}
	if e := watched.Entries[0]; e.Plays != 1 || e.Paused != nil {
		t.Errorf("played = %+v", e)
	}

	dvd := byID[paris].Copies[0].ID
	digital := byID[paris].Copies[1].ID
	if err := LendCopy(ctx, db, ann, dvd, ptr("Sam ")); err != nil {
		t.Fatal(err)
	}
	if err := LendCopy(ctx, db, ann, digital, ptr("Sam")); !errors.Is(err, ErrCantLend) {
		t.Errorf("lending a file = %v", err)
	}
	if err := LendCopy(ctx, db, stranger, dvd, ptr("Bob")); !errors.Is(err, ErrNotFound) {
		t.Errorf("lending someone else's copy = %v", err)
	}
	lent, _ := Library(ctx, db, ann, LibraryQuery{Shelf: "lent"})
	if lent.Total != 1 || lent.Lent != 1 || deref(lent.Entries[0].Copies[0].LentTo) != "Sam" || lent.Entries[0].Copies[0].LentAt == nil {
		t.Errorf("lent = %+v", lent)
	}
	if err := LendCopy(ctx, db, ann, dvd, nil); err != nil {
		t.Fatal(err)
	}
	tape := byID[adult].Copies[0].ID
	if err := LendCopy(ctx, db, ann, tape, ptr("Sam")); err != nil {
		t.Fatal(err)
	}
	if err := ChangeCopy(ctx, db, ann, tape, CopyChanges{Media: "digital"}); err != nil {
		t.Fatal(err)
	}
	if lent, _ := Library(ctx, db, ann, LibraryQuery{Shelf: "lent"}); lent.Total != 0 {
		t.Errorf("a lent tape changed into a file should stop being lent: %+v", lent)
	}
	if err := ChangeCopy(ctx, db, ann, tape, CopyChanges{Media: "vhs"}); err != nil {
		t.Fatal(err)
	}
	if err := LendCopy(ctx, db, ann, dvd, ptr("Sam")); err != nil {
		t.Fatal(err)
	}
	if lent, _ := Library(ctx, db, ann, LibraryQuery{Shelf: "lent"}); lent.Total != 1 {
		t.Errorf("lent again = %+v", lent)
	}
	if err := LendCopy(ctx, db, ann, dvd, nil); err != nil {
		t.Fatal(err)
	}
	if lent, _ := Library(ctx, db, ann, LibraryQuery{Shelf: "lent"}); lent.Total != 0 {
		t.Errorf("given back = %+v", lent)
	}
	if past, err := Library(ctx, db, ann, LibraryQuery{Limit: 2, Page: 9}); err != nil || len(past.Entries) != 0 || past.Total != 4 {
		t.Errorf("a page past the end should still say how many there are: %+v, %v", past, err)
	}
	for _, bad := range []LibraryQuery{{Shelf: "lnet"}, {Media: "uhd4k"}, {Kind: "episode"}, {Letter: "ab"}, {Limit: 500}, {Sort: "colour"}, {Order: "sideways"}} {
		if _, err := Library(ctx, db, ann, bad); !errors.Is(err, ErrLibraryQuery) {
			t.Errorf("%+v = %v", bad, err)
		}
	}

	if err := ChangeCopy(ctx, db, ann, dvd, CopyChanges{Media: "bluray", Resolution: "hd_1080p"}); err != nil {
		t.Fatal(err)
	}
	if err := ChangeCopy(ctx, db, ann, dvd, CopyChanges{Media: "digital"}); !errors.Is(err, ErrCopyExists) {
		t.Errorf("changing into a copy that's already there = %v", err)
	}
	if err := ChangeCopy(ctx, db, stranger, dvd, CopyChanges{Media: "dvd"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("changing someone else's copy = %v", err)
	}
	if err := RemoveCopy(ctx, db, kid.ID, dvd); !errors.Is(err, ErrShelvesKids) {
		t.Errorf("a kids profile removing = %v", err)
	}
	if err := RemoveCopy(ctx, db, stranger, dvd); !errors.Is(err, ErrNotFound) {
		t.Errorf("removing someone else's copy = %v", err)
	}
	if err := RemoveCopy(ctx, db, ann, digital); err != nil {
		t.Fatal(err)
	}
	if again, _ := Library(ctx, db, ann, LibraryQuery{Words: "paris"}); len(again.Entries[0].Copies) != 1 || again.Entries[0].Copies[0].Media != "bluray" {
		t.Errorf("after changes = %+v", again.Entries)
	}

	shelves, err := Shelves(ctx, db, ann, 10)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, s := range shelves {
		keys = append(keys, fmt.Sprintf("%s%s:%d", s.Key, s.Genre, s.Page.Total))
	}
	if fmt.Sprint(keys) != "[new:4 rewind:1 new_season:1 picks:1 unwatched:2 nobody:2]" {
		t.Errorf("shelves = %v", keys)
	}

	picked, err := PickFromLibrary(ctx, db, ann, LibraryQuery{})
	if err != nil || picked == nil || (picked.Item.Title.ID != thing && picked.Item.Title.ID != adult) {
		t.Errorf("pick = %+v, %v", picked, err)
	}
	if picked, err := PickFromLibrary(ctx, db, kid.ID, LibraryQuery{Kind: "movie"}); err != nil || picked == nil || picked.Item.Title.ID == adult {
		t.Errorf("a kids pick = %+v, %v", picked, err)
	}
	if picked, err := PickFromLibrary(ctx, db, stranger, LibraryQuery{}); err != nil || picked != nil {
		t.Errorf("an empty library's pick = %+v, %v", picked, err)
	}

	if retired, err := RetireTitle(ctx, db, adult); err != nil || retired {
		t.Errorf("a title someone owns shouldn't be retired: %v, %v", retired, err)
	}
}

func TestLibraryShelvesAndDetails(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	acct, ann := household(t, db, "ann")
	sam, err := AddProfile(ctx, db, acct, NewProfile{Name: "Sam", Kind: "person"})
	if err != nil {
		t.Fatal(err)
	}
	kid, err := AddProfile(ctx, db, acct, NewProfile{Name: "Ollie", Kind: "kids"})
	if err != nil {
		t.Fatal(err)
	}
	paris := catalogueTitle(t, db, "movie", WikidataTitle{QID: "Q1", Name: "Paris, Texas", Year: 1984, Sitelinks: 50})
	thing := catalogueTitle(t, db, "movie", WikidataTitle{QID: "Q2", Name: "The Thing", Year: 1982, Sitelinks: 60})
	peaks := catalogueTitle(t, db, "show", WikidataTitle{QID: "Q4", Name: "Twin Peaks", Year: 1990, Sitelinks: 80})
	next := aired(-30)
	if err := SaveOutline(ctx, db, peaks, []OutlineEpisode{
		{TMDBID: 11, Season: 1, Number: 1, FirstAired: aired(900)},
		{TMDBID: 12, Season: 1, Number: 2, FirstAired: aired(899)},
		{TMDBID: 21, Season: 2, Number: 1, FirstAired: aired(800)},
		{TMDBID: 22, Season: 2, Number: 2, FirstAired: aired(799)},
		{TMDBID: 31, Season: 3, Number: 1, FirstAired: next},
	}); err != nil {
		t.Fatal(err)
	}
	film := func(id int64) Ref { return Ref{Kind: "movie", IDs: IDs{Tethr: id}} }
	show := IDs{Tethr: peaks}
	if _, err := AddToLibrary(ctx, db, ann, "hand", []NewCopy{
		{Ref: film(paris), Media: "dvd"},
		{Ref: film(paris), Media: "digital"},
		{Ref: film(thing), Media: "bluray"},
		{Ref: Ref{Kind: "season", Show: show, Season: ptr(int32(1))}, Media: "dvd"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := AddHistory(ctx, db, Caller{ProfileID: ann}, []Watch{
		{Ref: film(paris), At: *aired(800)},
		{Ref: Ref{Kind: "episode", Show: show, Season: ptr(int32(1)), Number: ptr(int32(1))}, At: *aired(5)},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := AddHistory(ctx, db, Caller{ProfileID: sam.ID}, []Watch{{Ref: film(paris), At: *aired(3)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := Rate(ctx, db, ann, []Rating{{Ref: film(paris), Rating: 9}}); err != nil {
		t.Fatal(err)
	}
	if _, err := Rate(ctx, db, sam.ID, []Rating{{Ref: film(paris), Rating: 6}}); err != nil {
		t.Fatal(err)
	}
	if _, err := AddToWatchlist(ctx, db, ann, []Listing{{Ref: film(thing)}}); err != nil {
		t.Fatal(err)
	}
	moon := catalogueTitle(t, db, "movie", WikidataTitle{QID: "Q5", Name: "Moon", Year: 2009, Sitelinks: 40})
	if _, err := AddToLibrary(ctx, db, ann, "hand", []NewCopy{{Ref: film(moon), Media: "dvd"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := AddHistory(ctx, db, Caller{ProfileID: ann}, []Watch{{Ref: film(moon), Precision: "none"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := Rate(ctx, db, ann, []Rating{{Ref: film(moon), Rating: 8}}); err != nil {
		t.Fatal(err)
	}
	horror, err := CreateList(ctx, db, ann, ListChanges{Name: ptr("Horror nights"), Privacy: ptr("household")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AddToList(ctx, db, ann, horror.ID, []Listing{{Ref: film(thing)}}); err != nil {
		t.Fatal(err)
	}

	shelf := func(key string) string {
		t.Helper()
		page, err := Library(ctx, db, ann, LibraryQuery{Shelf: key})
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for _, e := range page.Entries {
			ids = append(ids, e.Item.Title.ID)
		}
		return fmt.Sprint(ids)
	}
	for key, want := range map[string][]int64{
		"watchlist":  {thing},
		"new_season": {peaks},
		"unfinished": {peaks},
		"rewatch":    {moon, paris},
		"nobody":     {thing},
		"twice":      {paris},
	} {
		if got := shelf(key); got != fmt.Sprint(want) {
			t.Errorf("%s = %s, want %v", key, got, want)
		}
	}
	all, err := Library(ctx, db, ann, LibraryQuery{})
	if err != nil || all.Watched != 3 || all.Total != 4 {
		t.Errorf("watched %d of %d, %v", all.Watched, all.Total, err)
	}

	d, err := LibraryDetails(ctx, db, ann, paris)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, m := range d.Household {
		lines = append(lines, fmt.Sprintf("%s %d %d %v", m.Name, m.Plays, m.Rating, m.You))
	}
	if fmt.Sprint(lines) != "[ann 1 9 true Sam 1 6 false Ollie 0 0 false]" || d.LastAt == nil || d.LastApp != "" {
		t.Errorf("paris = %v, last %v %q", lines, d.LastAt, d.LastApp)
	}
	if mine, err := LibraryDetails(ctx, db, kid.ID, paris); err != nil || len(mine.Household) != 1 || mine.Household[0].Name != "Ollie" {
		t.Errorf("a kids profile only sees itself: %+v, %v", mine.Household, err)
	}

	p, err := LibraryDetails(ctx, db, ann, peaks)
	if err != nil || p.Show == nil {
		t.Fatalf("peaks = %+v, %v", p, err)
	}
	if s := p.Show; s.Aired != 4 || s.Watched != 1 || s.Next == nil || s.Next.Season != 1 || s.Next.Number != 2 ||
		s.Latest != 2 || s.Coming == nil || s.Coming.Season != 3 || !s.Coming.At.Equal(*next) {
		t.Errorf("peaks progress = %+v next %+v coming %+v", s, s.Next, s.Coming)
	}
	th, err := LibraryDetails(ctx, db, ann, thing)
	if err != nil || !th.Watchlist || len(th.Lists) != 1 || th.Lists[0].Name != "Horror nights" {
		t.Errorf("thing lists = %+v, %v", th, err)
	}
	if _, err := LibraryDetails(ctx, db, ann, 999999); !errors.Is(err, ErrNotFound) {
		t.Errorf("a title that isn't there = %v", err)
	}
}
