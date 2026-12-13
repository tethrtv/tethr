package core

import (
	"context"
	"errors"
	"testing"

	"github.com/tethrtv/tethr/internal/dbtest"
)

func TestServerLibrary(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	acct, ann := household(t, db, "ann")
	plex, secret, err := AddMediaServer(ctx, db, acct, "plex")
	if err != nil {
		t.Fatal(err)
	}
	_, other, err := AddMediaServer(ctx, db, acct, "plex")
	if err != nil {
		t.Fatal(err)
	}
	items, err := LookUp(ctx, db, "show", IDs{TMDB: 1396}, true)
	if err != nil || len(items) != 1 {
		t.Fatalf("show = %+v, %v", items, err)
	}
	if err := SaveOutline(ctx, db, items[0].Title.ID, []OutlineEpisode{
		{TMDBID: 11, Season: 1, Number: 1, FirstAired: aired(900)},
		{TMDBID: 12, Season: 1, Number: 2, FirstAired: aired(899)},
	}); err != nil {
		t.Fatal(err)
	}
	matrix := Ref{Kind: "movie", IDs: IDs{TMDB: 603}}
	pilot := Ref{Kind: "episode", Show: IDs{TMDB: 1396}, Season: ptr(int32(1)), Number: ptr(int32(1))}
	if _, err := AddToLibrary(ctx, db, ann, "hand", []NewCopy{{Ref: matrix, Media: "bluray"}}); err != nil {
		t.Fatal(err)
	}

	sent := map[string]int{}
	send := func(secret, sync string, start, done bool, refs ...ServerCopy) ServerLibraryResult {
		t.Helper()
		sent[sync] += len(refs)
		got, err := SyncServerLibrary(ctx, db, ServerLibrary{Kind: "plex", Secret: secret, Sync: sync, Items: refs, Start: start, Done: done, Total: sent[sync]})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	first := send(secret, "a", true, false,
		ServerCopy{Ref: inception(), Copy: CopyChanges{Resolution: "uhd_4k", HDR: "dolby_vision"}},
		ServerCopy{Ref: matrix},
		ServerCopy{Ref: pilot},
		ServerCopy{Ref: Ref{Kind: "movie"}},
	)
	if first.Added != 3 || first.NotFound != 1 {
		t.Errorf("first chunk = %+v", first)
	}
	if got := send(secret, "a", false, true, ServerCopy{Ref: Ref{Kind: "episode", IDs: IDs{TMDB: 12}}}); got.Added != 1 || got.Removed != 0 || !got.Finished {
		t.Errorf("last chunk = %+v", got)
	}

	send(secret, "short", true, false, ServerCopy{Ref: pilot})
	if _, err := SyncServerLibrary(ctx, db, ServerLibrary{Kind: "plex", Secret: secret, Sync: "short", Done: true, Total: 5}); !errors.Is(err, ErrSnapshotShort) {
		t.Errorf("a snapshot missing a chunk = %v", err)
	}
	if got := send(secret, "retry", true, false, ServerCopy{Ref: Ref{Kind: "episode", IDs: IDs{TMDB: 12}}}); got.Kept != 1 {
		t.Errorf("a short snapshot shouldn't remove anything = %+v", got)
	}

	again := send(secret, "b", true, true,
		ServerCopy{Ref: inception(), Copy: CopyChanges{Resolution: "uhd_4k", HDR: "dolby_vision"}},
		ServerCopy{Ref: pilot},
	)
	if again.Added != 0 || again.Kept != 2 || again.Removed != 2 {
		t.Errorf("a second snapshot should drop what's gone = %+v", again)
	}
	if _, err := SyncServerLibrary(ctx, db, ServerLibrary{Kind: "plex", Secret: secret, Sync: "empty", Start: true, Done: true}); !errors.Is(err, ErrSnapshotEmpty) {
		t.Errorf("an empty snapshot from a server with copies = %v", err)
	}
	if got := send(secret, "requality", true, true,
		ServerCopy{Ref: inception(), Copy: CopyChanges{Resolution: "hd_1080p"}},
		ServerCopy{Ref: pilot},
	); got.Kept != 2 || got.Removed != 0 {
		t.Errorf("after an empty snapshot nothing should be gone = %+v", got)
	}
	if got := send(other, "x", true, true, ServerCopy{Ref: inception()}); got.Added != 1 {
		t.Errorf("a second server keeps its own copy = %+v", got)
	}
	if got := send(secret, "a", false, true); !got.Stale || got.Finished || got.Removed != 0 {
		t.Errorf("finishing an old snapshot shouldn't remove anything = %+v", got)
	}

	page, err := Library(ctx, db, ann, LibraryQuery{Kind: "movie"})
	if err != nil {
		t.Fatal(err)
	}
	sources := map[string]int{}
	for _, e := range page.Entries {
		for _, c := range e.Copies {
			sources[c.Source]++
		}
	}
	if sources["hand"] != 1 || sources["server"] != 2 {
		t.Errorf("copies by source = %v", sources)
	}

	if _, err := SyncServerLibrary(ctx, db, ServerLibrary{Kind: "plex", Secret: "nope", Sync: "a"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown server = %v", err)
	}
	before, err := LastActivities(ctx, db, ann)
	if err != nil {
		t.Fatal(err)
	}
	if err := RemoveMediaServer(ctx, db, acct, plex.ID); err != nil {
		t.Fatal(err)
	}
	page, err = Library(ctx, db, ann, LibraryQuery{})
	if err != nil {
		t.Fatal(err)
	}
	left := 0
	for _, e := range page.Entries {
		for _, c := range e.Copies {
			if c.Source == "server" {
				left++
			}
		}
	}
	if left != 1 {
		t.Errorf("only the other server's copy should be left, got %d", left)
	}
	activity, err := LastActivities(ctx, db, ann)
	if err != nil || !activity.Marks["movies.collected_at"].After(before.Marks["movies.collected_at"]) {
		t.Errorf("removing a server should mark the collection changed: %+v, %v", activity.Marks, err)
	}
}
