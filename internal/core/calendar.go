package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tethrtv/tethr/internal/store"
)

const (
	calendarDaysBack  = 14
	calendarDaysAhead = 90
)

type CalendarFeed struct {
	Profile string
	Events  []CalendarEvent
}

type CalendarEvent struct {
	UID     string
	Show    string
	Slug    string
	Season  int32
	Number  int32
	Date    time.Time
	At      *time.Time
	Minutes int32
	TVmaze  bool
}

func CalendarToken(ctx context.Context, db *pgxpool.Pool, profileID int64) (string, error) {
	fresh, err := randomToken()
	if err != nil {
		return "", err
	}
	token, err := store.New(db).CalendarToken(ctx, store.CalendarTokenParams{ID: profileID, Fresh: fresh})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return token, err
}

func ResetCalendarToken(ctx context.Context, db *pgxpool.Pool, profileID int64) (string, error) {
	fresh, err := randomToken()
	if err != nil {
		return "", err
	}
	token, err := store.New(db).ResetCalendarToken(ctx, store.ResetCalendarTokenParams{ID: profileID, Fresh: fresh})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return token, err
}

func Calendar(ctx context.Context, db *pgxpool.Pool, token string) (CalendarFeed, error) {
	return calendar(ctx, store.New(db), token, time.Now().UTC().Truncate(24*time.Hour))
}

func calendar(ctx context.Context, q *store.Queries, token string, today time.Time) (CalendarFeed, error) {
	p, err := q.ProfileByCalendarToken(ctx, &token)
	if errors.Is(err, pgx.ErrNoRows) {
		return CalendarFeed{}, ErrNotFound
	}
	if err != nil {
		return CalendarFeed{}, err
	}
	f, err := followed(ctx, q, p.ID)
	if err != nil {
		return CalendarFeed{}, err
	}
	c, err := loadCatalogue(ctx, q, 0, f.ids, nil)
	if err != nil {
		return CalendarFeed{}, err
	}
	from, to := today.AddDate(0, 0, -calendarDaysBack), today.AddDate(0, 0, calendarDaysAhead)
	feed := CalendarFeed{Profile: p.Name}
	for _, id := range f.ids {
		show := c.titles[id]
		for _, a := range f.airings[id] {
			if a.Season == 0 || a.Date == nil || a.Date.Before(from) || a.Date.After(to) ||
				slices.Contains(f.hiddenSeasons[id], a.Season) || !f.started[id] && a.Number != 1 {
				continue
			}
			e := CalendarEvent{Show: cmp.Or(deref(show.Name), "Untitled show"), Slug: show.Slug, Season: a.Season, Number: a.Number, Date: *a.Date, At: a.At, TVmaze: a.FromTVmaze, Minutes: 30}
			if a.Runtime != nil && *a.Runtime > 0 {
				e.Minutes = *a.Runtime
			} else if show.RuntimeMinutes != nil && *show.RuntimeMinutes > 0 {
				e.Minutes = int32(*show.RuntimeMinutes)
			}
			if a.ID != 0 {
				e.UID = fmt.Sprintf("episode-%d@tethr.tv", a.ID)
			} else {
				e.UID = fmt.Sprintf("tvmaze-%d@tethr.tv", a.TVmazeID)
			}
			feed.Events = append(feed.Events, e)
		}
	}
	slices.SortStableFunc(feed.Events, func(a, b CalendarEvent) int {
		return cmp.Or(a.Date.Compare(b.Date), cmp.Compare(a.Show, b.Show), cmp.Compare(a.Season, b.Season), cmp.Compare(a.Number, b.Number))
	})
	return feed, nil
}
