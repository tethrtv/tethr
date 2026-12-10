package core

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tethrtv/tethr/internal/store"
)

var (
	ErrInvalidSharing = errors.New("sharing is private, household or public")
	ErrSharingOutside = errors.New("kids and guest profiles can only share with their household")
	ErrFollowYourself = errors.New("profiles in your household can't be followed")
	ErrNotShown       = errors.New("that isn't shown to you")
)

const (
	profileRecent     = 20
	profileRatings    = 20
	profileFavourites = 50
	feedDays          = 14
	feedLimit         = 60
)

type Sharing struct {
	Recent, Ratings, Favourites, Year string
}

type SharingChanges struct {
	Recent, Ratings, Favourites, Year *string
}

func (c SharingChanges) check(kind string) error {
	for _, v := range []*string{c.Recent, c.Ratings, c.Favourites, c.Year} {
		switch {
		case v == nil:
		case *v != "private" && *v != "household" && *v != "public":
			return ErrInvalidSharing
		case *v == "public" && !goesOutside(kind):
			return ErrSharingOutside
		}
	}
	return nil
}

func ProfileSharing(p store.Profile) Sharing {
	return Sharing{Recent: p.ShareRecent, Ratings: p.ShareRatings, Favourites: p.ShareFavourites, Year: p.ShareYear}
}

func shown(level string, home bool) bool {
	return level == "public" || level == "household" && home
}

type Play struct {
	Item Item
	Day  time.Time
}

type Rated struct {
	Item   Item
	Rating int16
	Day    time.Time
}

type Person struct {
	Username   string
	Name       string
	FollowedAt time.Time
}

type FollowedActivity struct {
	Person Person
	Item   Item
	Day    time.Time
	Rating int16
	at     time.Time
}

func day(at time.Time, precision string, loc *time.Location) time.Time {
	if precision == "day" {
		loc = time.UTC
	}
	t := at.In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func location(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

type viewing struct {
	profile store.Profile
	home    bool
	kids    bool
}

func viewProfile(ctx context.Context, q *store.Queries, viewer int64, username string) (viewing, error) {
	p, err := profileByUsername(ctx, q, username)
	if err != nil {
		return viewing{}, err
	}
	v := viewing{profile: p}
	if viewer != 0 {
		vp, err := q.ProfileByID(ctx, viewer)
		if err != nil {
			return viewing{}, err
		}
		v.home = vp.HouseholdID == p.HouseholdID
		v.kids = vp.Kind == "kids"
		if !v.home && !goesOutside(vp.Kind) {
			return viewing{}, ErrOutsideHousehold
		}
	}
	if !v.home && !goesOutside(p.Kind) {
		v.profile.ShareRecent, v.profile.ShareRatings, v.profile.ShareFavourites, v.profile.ShareYear = "private", "private", "private", "private"
	}
	return v, nil
}

func addSections(ctx context.Context, q *store.Queries, viewer int64, v viewing, out *PublicProfile) error {
	p := v.profile
	loc := time.UTC
	if shown(p.ShareRecent, v.home) || shown(p.ShareYear, v.home) {
		tz, err := q.ProfileTimeZone(ctx, p.ID)
		if err != nil {
			return err
		}
		loc = location(tz)
	}
	if shown(p.ShareRecent, v.home) {
		rows, err := q.ProfileRecentPlays(ctx, store.ProfileRecentPlaysParams{ProfileID: p.ID, ForKids: v.kids, Lim: profileRecent})
		if err != nil {
			return err
		}
		var titleIDs, episodeIDs []int64
		for _, r := range rows {
			titleIDs = append(titleIDs, r.TitleID)
			if r.EpisodeID != nil {
				episodeIDs = append(episodeIDs, *r.EpisodeID)
			}
		}
		c, err := loadCatalogue(ctx, q, viewer, titleIDs, episodeIDs)
		if err != nil {
			return err
		}
		out.Recent = make([]Play, 0, len(rows))
		for _, r := range rows {
			out.Recent = append(out.Recent, Play{Item: c.item(r.TitleID, nil, r.EpisodeID), Day: day(r.WatchedAt, r.Precision, loc)})
		}
	}
	if shown(p.ShareRatings, v.home) {
		rated, err := titleRatings(ctx, q, p.ID, v.kids, 1, false, profileRatings)
		if err != nil {
			return err
		}
		out.Ratings = rated
	}
	if shown(p.ShareFavourites, v.home) {
		rated, err := titleRatings(ctx, q, p.ID, v.kids, 9, true, profileFavourites)
		if err != nil {
			return err
		}
		out.Favourites = make([]Item, 0, len(rated))
		for _, r := range rated {
			out.Favourites = append(out.Favourites, r.Item)
		}
	}
	if shown(p.ShareYear, v.home) {
		years, err := q.ProfilePlayYears(ctx, store.ProfilePlayYearsParams{ProfileID: p.ID, Tz: loc.String(), ForKids: v.kids})
		if err != nil {
			return err
		}
		out.Years = make([]int, 0, len(years))
		for _, y := range years {
			out.Years = append(out.Years, int(y))
		}
	}
	return nil
}

func titleRatings(ctx context.Context, q *store.Queries, profileID int64, kids bool, atLeast int16, bestFirst bool, limit int32) ([]Rated, error) {
	rows, err := q.ProfileTitleRatings(ctx, store.ProfileTitleRatingsParams{ProfileID: profileID, AtLeast: atLeast, ForKids: kids, BestFirst: bestFirst, Lim: limit})
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.TitleID)
	}
	c, err := loadCatalogue(ctx, q, 0, ids, nil)
	if err != nil {
		return nil, err
	}
	out := make([]Rated, 0, len(rows))
	for _, r := range rows {
		out = append(out, Rated{Item: c.item(r.TitleID, nil, nil), Rating: r.Rating, Day: day(r.RatedAt, "day", time.UTC)})
	}
	return out, nil
}

func UserYear(ctx context.Context, db *pgxpool.Pool, viewer int64, username string, year int, now time.Time) (YearInReview, error) {
	q := store.New(db)
	v, err := viewProfile(ctx, q, viewer, username)
	if err != nil {
		return YearInReview{}, err
	}
	if !shown(v.profile.ShareYear, v.home) {
		return YearInReview{}, ErrNotShown
	}
	tz, err := q.ProfileTimeZone(ctx, v.profile.ID)
	if err != nil {
		return YearInReview{}, err
	}
	off, err := q.TitlesOffProfile(ctx, v.profile.ID)
	if err != nil {
		return YearInReview{}, err
	}
	skip := map[int64]bool{}
	for _, id := range off {
		skip[id] = true
	}
	loc := location(tz)
	y, err := yearOf(ctx, db, v.profile.ID, year, loc, now, skip, v.kids)
	if err != nil {
		return y, err
	}
	years, err := q.ProfilePlayYears(ctx, store.ProfilePlayYearsParams{ProfileID: v.profile.ID, Tz: loc.String(), ForKids: v.kids})
	if err != nil {
		return YearInReview{}, err
	}
	y.Years = make([]int, 0, len(years))
	for _, n := range years {
		y.Years = append(y.Years, int(n))
	}
	y.withoutTimes(loc)
	return y, nil
}

func (y *YearInReview) withoutTimes(loc *time.Location) {
	y.Hours = [24]int{}
	for i, f := range y.FilmsSeen {
		if f.Precision == "time" {
			at := f.At.In(loc)
			f.At = time.Date(at.Year(), at.Month(), at.Day(), 12, 0, 0, 0, time.UTC)
			f.Precision = "day"
			y.FilmsSeen[i] = f
		}
	}
	for _, e := range []*Entry{y.First, y.Latest} {
		if e != nil && e.Precision == "time" {
			at := e.At.In(loc)
			e.At = time.Date(at.Year(), at.Month(), at.Day(), 12, 0, 0, 0, time.UTC)
			e.Precision = "day"
		}
	}
}

func KeepOffProfile(ctx context.Context, db *pgxpool.Pool, profileID, titleID int64) error {
	q := store.New(db)
	titles, err := q.CatalogueTitles(ctx, []int64{titleID})
	if err != nil {
		return err
	}
	if len(titles) == 0 {
		return ErrNotFound
	}
	return q.HideItem(ctx, store.HideItemParams{ProfileID: profileID, Section: "profile", TitleID: titleID})
}

func PutBackOnProfile(ctx context.Context, db *pgxpool.Pool, profileID, titleID int64) error {
	_, err := store.New(db).UnhideItem(ctx, store.UnhideItemParams{ProfileID: profileID, Section: "profile", TitleID: titleID})
	return err
}

func KeptOffProfile(ctx context.Context, db *pgxpool.Pool, profileID int64) ([]Entry, error) {
	q := store.New(db)
	rows, err := q.HiddenItems(ctx, store.HiddenItemsParams{ProfileID: profileID, Section: "profile"})
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.TitleID)
	}
	c, err := loadCatalogue(ctx, q, 0, ids, nil)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(rows))
	for _, r := range rows {
		out = append(out, Entry{At: r.HiddenAt, Item: c.item(r.TitleID, nil, nil)})
	}
	return out, nil
}

func IsOffProfile(ctx context.Context, db *pgxpool.Pool, profileID, titleID int64) (bool, error) {
	return store.New(db).OffProfile(ctx, store.OffProfileParams{ProfileID: profileID, TitleID: titleID})
}

func canFollow(ctx context.Context, q *store.Queries, viewer int64, target store.Profile) error {
	v, err := q.ProfileByID(ctx, viewer)
	if err != nil {
		return err
	}
	if v.HouseholdID == target.HouseholdID {
		return ErrFollowYourself
	}
	if !goesOutside(v.Kind) || !goesOutside(target.Kind) {
		return ErrOutsideHousehold
	}
	return nil
}

func FollowProfile(ctx context.Context, db *pgxpool.Pool, viewer int64, username string) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		q := store.New(tx)
		p, err := profileByUsername(ctx, q, username)
		if err != nil {
			return err
		}
		if err := canFollow(ctx, q, viewer, p); err != nil {
			return err
		}
		return q.FollowProfile(ctx, store.FollowProfileParams{FollowerID: viewer, ProfileID: p.ID})
	})
}

func UnfollowProfile(ctx context.Context, db *pgxpool.Pool, viewer int64, username string) error {
	q := store.New(db)
	p, err := profileByUsername(ctx, q, username)
	if err != nil {
		return err
	}
	_, err = q.UnfollowProfile(ctx, store.UnfollowProfileParams{FollowerID: viewer, ProfileID: p.ID})
	return err
}

func RemoveFollower(ctx context.Context, db *pgxpool.Pool, profileID int64, username string) error {
	q := store.New(db)
	p, err := profileByUsername(ctx, q, username)
	if err != nil {
		return err
	}
	_, err = q.UnfollowProfile(ctx, store.UnfollowProfileParams{FollowerID: p.ID, ProfileID: profileID})
	return err
}

func person(username, name string, private bool, at time.Time) Person {
	p := Person{Username: username, FollowedAt: at}
	if !private {
		p.Name = name
	}
	return p
}

func Following(ctx context.Context, db *pgxpool.Pool, profileID int64) ([]Person, error) {
	rows, err := store.New(db).FollowedProfiles(ctx, profileID)
	if err != nil {
		return nil, err
	}
	out := make([]Person, 0, len(rows))
	for _, r := range rows {
		out = append(out, person(r.Username, r.Name, r.Private || r.Kind == "kids", r.FollowedAt))
	}
	return out, nil
}

func Followers(ctx context.Context, db *pgxpool.Pool, profileID int64) ([]Person, error) {
	rows, err := store.New(db).ProfileFollowers(ctx, profileID)
	if err != nil {
		return nil, err
	}
	out := make([]Person, 0, len(rows))
	for _, r := range rows {
		out = append(out, person(r.Username, r.Name, r.Private || r.Kind == "kids", r.FollowedAt))
	}
	return out, nil
}

func FollowingActivity(ctx context.Context, db *pgxpool.Pool, profileID int64, now time.Time) ([]FollowedActivity, error) {
	q := store.New(db)
	since := now.AddDate(0, 0, -feedDays)
	plays, err := q.FollowedPlays(ctx, store.FollowedPlaysParams{FollowerID: profileID, Since: since, Lim: feedLimit})
	if err != nil {
		return nil, err
	}
	ratings, err := q.FollowedRatings(ctx, store.FollowedRatingsParams{FollowerID: profileID, Since: since, Lim: feedLimit})
	if err != nil {
		return nil, err
	}
	var titleIDs, episodeIDs []int64
	for _, p := range plays {
		titleIDs = append(titleIDs, p.TitleID)
		if p.EpisodeID != nil {
			episodeIDs = append(episodeIDs, *p.EpisodeID)
		}
	}
	for _, r := range ratings {
		titleIDs = append(titleIDs, r.TitleID)
	}
	c, err := loadCatalogue(ctx, q, profileID, titleIDs, episodeIDs)
	if err != nil {
		return nil, err
	}
	out := make([]FollowedActivity, 0, len(plays)+len(ratings))
	for _, p := range plays {
		out = append(out, FollowedActivity{
			Person: person(p.Username, p.Name, p.Private, time.Time{}),
			Item:   c.item(p.TitleID, nil, p.EpisodeID),
			Day:    day(p.WatchedAt, p.Precision, location(p.TimeZone)),
			at:     p.WatchedAt,
		})
	}
	for _, r := range ratings {
		out = append(out, FollowedActivity{
			Person: person(r.Username, r.Name, r.Private, time.Time{}),
			Item:   c.item(r.TitleID, nil, nil),
			Day:    day(r.RatedAt, "time", location(r.TimeZone)),
			Rating: r.Rating,
			at:     r.RatedAt,
		})
	}
	slices.SortStableFunc(out, func(a, b FollowedActivity) int { return cmp.Compare(b.at.UnixNano(), a.at.UnixNano()) })
	if len(out) > feedLimit {
		out = out[:feedLimit]
	}
	return out, nil
}
