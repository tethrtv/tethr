package core

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/tethrtv/tethr/internal/dbtest"
	"github.com/tethrtv/tethr/internal/store"
)

func TestProfileSections(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	nathanAccount, _ := signedUpAccount(t, db)
	_, mine, _ := Me(ctx, db, nathanAccount)
	nathan := mine[0].ID
	sam, _ := AddProfile(ctx, db, nathanAccount, NewProfile{Name: "Sam", Kind: "person"})
	kid, _ := AddProfile(ctx, db, nathanAccount, NewProfile{Name: "Ruby", Kind: "kids"})
	otherAcc, _ := otherAccount(t, db)
	_, theirs, _ := Me(ctx, db, otherAcc)
	other := theirs[0].ID
	matrix := Ref{Kind: "movie", IDs: IDs{TMDB: 603}}

	evening := time.Date(2026, 3, 2, 21, 30, 0, 0, time.UTC)
	if _, err := AddHistory(ctx, db, Caller{ProfileID: nathan}, []Watch{
		{Ref: episode(1, 1), At: evening},
		{Ref: inception(), At: evening.Add(time.Hour)},
		{Ref: matrix, At: evening.Add(2 * time.Hour)},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := Rate(ctx, db, nathan, []Rating{{Ref: inception(), Rating: 10}, {Ref: matrix, Rating: 6}}); err != nil {
		t.Fatal(err)
	}

	page, err := ProfilePage(ctx, db, other, "nathan")
	if err != nil || page.Recent != nil || page.Ratings != nil || page.Favourites != nil || page.Years != nil {
		t.Fatalf("everything starts hidden = %+v, %v", page, err)
	}
	if !page.CanFollow || page.Following {
		t.Errorf("someone outside can follow = %+v", page)
	}

	household := "household"
	if _, err := UpdateProfile(ctx, db, nathanAccount, nathan, ProfileChanges{Sharing: SharingChanges{Recent: &household, Ratings: &household}}); err != nil {
		t.Fatal(err)
	}
	if page, _ := ProfilePage(ctx, db, other, "nathan"); page.Recent != nil {
		t.Errorf("household sharing seen from outside = %+v", page.Recent)
	}
	home, err := ProfilePage(ctx, db, sam.ID, "nathan")
	if err != nil || len(home.Recent) != 3 || len(home.Ratings) != 2 || home.Favourites != nil || home.CanFollow {
		t.Fatalf("the household's view = %+v, %v", home, err)
	}
	if got := home.Recent[0].Day; !got.Equal(time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)) || got.Hour() != 0 {
		t.Errorf("a play's day = %v", got)
	}

	public := "public"
	if _, err := UpdateProfile(ctx, db, nathanAccount, nathan, ProfileChanges{Sharing: SharingChanges{Recent: &public, Favourites: &public, Year: &public}}); err != nil {
		t.Fatal(err)
	}
	out, err := ProfilePage(ctx, db, other, "nathan")
	if err != nil || len(out.Recent) != 3 || out.Ratings != nil || len(out.Favourites) != 1 || len(out.Years) != 1 || out.Years[0] != 2026 {
		t.Fatalf("public sharing from outside = %+v, %v", out, err)
	}
	if signedOut, _ := ProfilePage(ctx, db, 0, "nathan"); len(signedOut.Recent) != 3 || signedOut.CanFollow {
		t.Errorf("signed out = %+v", signedOut)
	}

	film, err := store.New(db).TitleByTMDB(ctx, store.TitleByTMDBParams{TmdbID: ptr(int32(27205)), Kind: "movie"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AddHistory(ctx, db, Caller{ProfileID: nathan}, []Watch{{Ref: inception(), At: evening.AddDate(-1, 0, 0)}}); err != nil {
		t.Fatal(err)
	}
	if err := KeepOffProfile(ctx, db, nathan, film.ID); err != nil {
		t.Fatal(err)
	}
	out, _ = ProfilePage(ctx, db, other, "nathan")
	if len(out.Recent) != 2 || len(out.Favourites) != 0 || len(out.Years) != 1 {
		t.Errorf("a title kept off = %+v", out)
	}
	if off, _ := IsOffProfile(ctx, db, nathan, film.ID); !off {
		t.Error("kept off isn't reported")
	}
	if kept, _ := KeptOffProfile(ctx, db, nathan); len(kept) != 1 || kept[0].Item.Title.ID != film.ID {
		t.Errorf("kept off list = %+v", kept)
	}
	y, err := UserYear(ctx, db, other, "nathan", 2026, evening.AddDate(0, 1, 0))
	if err != nil || y.Plays != 2 || y.Films != 1 || y.Hours != [24]int{} || len(y.Years) != 1 {
		t.Errorf("someone's year without the kept-off film or hours = %+v, %v", y, err)
	}
	if y.Latest == nil || y.Latest.Precision != "day" {
		t.Errorf("the latest play keeps its time = %+v", y.Latest)
	}
	all, err := UserYear(ctx, db, other, "nathan", AllTime, evening.AddDate(0, 1, 0))
	if err != nil || all.Plays != y.Plays || all.Films != 1 || all.Hours != [24]int{} || len(all.ByYear) != 1 {
		t.Errorf("someone's all time without the kept-off film = %+v, %v", all, err)
	}
	for _, g := range all.Genres {
		if slices.Contains(g.Titles, film.ID) {
			t.Errorf("the kept-off film is in %s", g.Key)
		}
	}
	if err := PutBackOnProfile(ctx, db, nathan, film.ID); err != nil {
		t.Fatal(err)
	}
	if out, _ := ProfilePage(ctx, db, other, "nathan"); len(out.Recent) != 4 || len(out.Years) != 2 {
		t.Errorf("put back = %+v", out.Recent)
	}

	if _, err := UpdateProfile(ctx, db, nathanAccount, kid.ID, ProfileChanges{Sharing: SharingChanges{Recent: &public}}); !errors.Is(err, ErrSharingOutside) {
		t.Errorf("kids sharing with anyone = %v", err)
	}
	bad := "friends"
	if _, err := UpdateProfile(ctx, db, nathanAccount, nathan, ProfileChanges{Sharing: SharingChanges{Year: &bad}}); !errors.Is(err, ErrInvalidSharing) {
		t.Errorf("an unknown level = %v", err)
	}
	if _, err := UserYear(ctx, db, other, sam.Username, 2026, evening); !errors.Is(err, ErrNotShown) {
		t.Errorf("a year that isn't shared = %v", err)
	}
}

func TestFollowingPeople(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	nathanAccount, _ := signedUpAccount(t, db)
	_, mine, _ := Me(ctx, db, nathanAccount)
	nathan := mine[0].ID
	sam, _ := AddProfile(ctx, db, nathanAccount, NewProfile{Name: "Sam", Kind: "person"})
	kid, _ := AddProfile(ctx, db, nathanAccount, NewProfile{Name: "Ruby", Kind: "kids"})
	otherAcc, _ := otherAccount(t, db)
	_, theirs, _ := Me(ctx, db, otherAcc)
	other := theirs[0].ID

	if err := FollowProfile(ctx, db, other, "nathan"); err != nil {
		t.Fatal(err)
	}
	if err := FollowProfile(ctx, db, other, "nathan"); err != nil {
		t.Errorf("following twice = %v", err)
	}
	if err := FollowProfile(ctx, db, sam.ID, "nathan"); !errors.Is(err, ErrFollowYourself) {
		t.Errorf("following the household = %v", err)
	}
	if err := FollowProfile(ctx, db, other, kid.Username); !errors.Is(err, ErrOutsideHousehold) {
		t.Errorf("following kids = %v", err)
	}
	if err := FollowProfile(ctx, db, kid.ID, "other"); !errors.Is(err, ErrOutsideHousehold) {
		t.Errorf("kids following = %v", err)
	}
	if err := FollowProfile(ctx, db, other, "nobody"); !errors.Is(err, ErrNotFound) {
		t.Errorf("following nobody = %v", err)
	}
	if page, _ := ProfilePage(ctx, db, other, "nathan"); !page.Following {
		t.Error("the page doesn't say you follow")
	}

	following, err := Following(ctx, db, other)
	if err != nil || len(following) != 1 || following[0].Username != "nathan" || following[0].Name != "" {
		t.Errorf("following a private profile = %+v, %v", following, err)
	}
	followers, err := Followers(ctx, db, nathan)
	if err != nil || len(followers) != 1 || followers[0].Username != "other" {
		t.Errorf("followers = %+v, %v", followers, err)
	}

	now := time.Now()
	if _, err := AddHistory(ctx, db, Caller{ProfileID: nathan}, []Watch{{Ref: inception(), At: now.Add(-time.Hour)}, {Ref: episode(1, 1), At: now.AddDate(0, 0, -30)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := Rate(ctx, db, nathan, []Rating{{Ref: inception(), Rating: 9}}); err != nil {
		t.Fatal(err)
	}
	if feed, _ := FollowingActivity(ctx, db, other, now); len(feed) != 0 {
		t.Errorf("activity that isn't shared with anyone = %+v", feed)
	}
	public := "public"
	if _, err := UpdateProfile(ctx, db, nathanAccount, nathan, ProfileChanges{Sharing: SharingChanges{Recent: &public, Ratings: &public}}); err != nil {
		t.Fatal(err)
	}
	feed, err := FollowingActivity(ctx, db, other, now)
	if err != nil || len(feed) != 2 || feed[0].Rating != 9 || feed[1].Rating != 0 || feed[0].Person.Username != "nathan" {
		t.Errorf("activity from someone followed = %+v, %v", feed, err)
	}

	if err := RemoveFollower(ctx, db, nathan, "other"); err != nil {
		t.Fatal(err)
	}
	if feed, _ := FollowingActivity(ctx, db, other, now); len(feed) != 0 {
		t.Errorf("after being removed = %+v", feed)
	}
	if err := FollowProfile(ctx, db, other, "nathan"); err != nil {
		t.Fatal(err)
	}
	if err := UnfollowProfile(ctx, db, other, "nathan"); err != nil {
		t.Fatal(err)
	}
	if following, _ := Following(ctx, db, other); len(following) != 0 {
		t.Errorf("after unfollowing = %+v", following)
	}
}
