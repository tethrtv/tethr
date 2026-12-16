package api

import (
	"context"
	"errors"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/tethrtv/tethr/internal/core"
)

const allTimeLimit = 30 * time.Second

var badZone = problem("invalid_time_zone", "Give a time zone by name, such as Europe/London.")

func zoneParam(tz *string) (*time.Location, bool) {
	if tz == nil || *tz == "" {
		return time.UTC, true
	}
	return zone(*tz)
}

func (s *Server) GetYear(ctx context.Context, req GetYearRequestObject) (GetYearResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return GetYear404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return GetYear401JSONResponse(notConnected), err
	}
	loc, known := zoneParam(req.Params.Tz)
	if !known {
		return GetYear400JSONResponse{badZone}, nil
	}
	if req.Year == core.AllTime {
		return GetYear404JSONResponse(problem("not_found", "There’s no year 0. All time is at /v1/stats.")), nil
	}
	y, err := core.Year(ctx, s.DB, c.ProfileID, req.Year, loc, time.Now())
	if errors.Is(err, core.ErrNotFound) {
		return GetYear404JSONResponse(problem("not_started", "That year hasn’t started yet.")), nil
	}
	if err != nil {
		return nil, err
	}
	return GetYear200JSONResponse(toYear(ctx, y)), nil
}

func (s *Server) GetAllTime(ctx context.Context, req GetAllTimeRequestObject) (GetAllTimeResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return GetAllTime404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return GetAllTime401JSONResponse(notConnected), err
	}
	loc, known := zoneParam(req.Params.Tz)
	if !known {
		return GetAllTime400JSONResponse{badZone}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, allTimeLimit)
	defer cancel()
	y, err := core.Year(ctx, s.DB, c.ProfileID, core.AllTime, loc, time.Now())
	if err != nil {
		return nil, err
	}
	return GetAllTime200JSONResponse(toYear(ctx, y)), nil
}

func toSlices(from []core.Slice) []StatsSlice {
	out := make([]StatsSlice, 0, len(from))
	for _, s := range from {
		slice := StatsSlice{Key: s.Key, Plays: s.Plays, Minutes: s.Minutes, Titles: s.Titles}
		if s.Name != "" {
			slice.Name = &s.Name
		}
		out = append(out, slice)
	}
	return out
}

func toYear(ctx context.Context, y core.YearInReview) Year {
	out := Year{
		Year:               y.Year,
		Through:            openapi_types.Date{Time: y.Through},
		Plays:              y.Plays,
		Episodes:           y.Episodes,
		Films:              y.Films,
		Minutes:            y.Minutes,
		PlaysWithoutLength: y.Unknown,
		NewShows:           y.NewShows,
		Rewatched:          y.Rewatched,
		Days:               make([]YearDay, 0, len(y.Days)),
		Hours:              y.Hours[:],
		Shows:              make([]YearShow, 0, len(y.Shows)),
		FilmPlays:          make([]YearFilm, 0, len(y.FilmsSeen)),
		Run:                YearRun{Days: y.Run.Days},
		Years:              y.Years,
		ByYear:             make([]YearTotal, 0, len(y.ByYear)),
		Genres:             toSlices(y.Genres),
		Decades:            toSlices(y.Decades),
		Countries:          toSlices(y.Countries),
		Languages:          toSlices(y.Languages),
		Networks:           toSlices(y.Networks),
		Studios:            toSlices(y.Studios),
	}
	for _, t := range y.ByYear {
		out.ByYear = append(out.ByYear, YearTotal{Year: t.Year, Plays: t.Plays, Minutes: t.Minutes})
	}
	if out.Years == nil {
		out.Years = []int{}
	}
	for _, d := range y.Days {
		titles := d.Titles
		if titles == nil {
			titles = []int64{}
		}
		out.Days = append(out.Days, YearDay{Plays: d.Plays, Minutes: d.Minutes, Titles: titles})
	}
	for _, sh := range y.Shows {
		out.Shows = append(out.Shows, YearShow{Show: toItem(ctx, sh.Show).Title, Episodes: sh.Episodes, Minutes: sh.Minutes, New: sh.New})
	}
	for _, f := range y.FilmsSeen {
		out.FilmPlays = append(out.FilmPlays, YearFilm{Film: toItem(ctx, f.Film).Title, WatchedAt: f.At, Precision: YearFilmPrecision(f.Precision), New: f.New, Again: f.Again})
	}
	if y.Run.Days > 0 {
		out.Run.From = &openapi_types.Date{Time: y.Run.From}
	}
	if b := y.Busiest; b != nil {
		out.Busiest = &BusiestDay{Date: openapi_types.Date{Time: b.Date}, Plays: b.Plays, Minutes: b.Minutes, Item: toItem(ctx, b.Title), ItemPlays: b.TitlePlays}
	}
	for _, e := range []struct {
		from *core.Entry
		to   **Watch
	}{{y.First, &out.First}, {y.Latest, &out.Latest}} {
		if e.from != nil {
			*e.to = &Watch{Id: e.from.ID, WatchedAt: e.from.At, Precision: WatchPrecision(e.from.Precision), Action: WatchAction(e.from.Action), Item: toItem(ctx, e.from.Item)}
		}
	}
	return out
}

func zone(name string) (*time.Location, bool) {
	loc, err := time.LoadLocation(name)
	return loc, err == nil && name != "Local"
}
