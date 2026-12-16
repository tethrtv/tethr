package core

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tethrtv/tethr/internal/store"
)

type YearDay struct {
	Plays   int
	Minutes int
	Titles  []int64
}

type Slice struct {
	Key, Name string
	Plays     int
	Minutes   int
	Titles    []int64
}

type Breakdowns struct {
	Genres, Decades, Countries, Languages, Networks, Studios []Slice
}

type YearTotal struct {
	Year, Plays, Minutes int
}

type YearShow struct {
	Show     Item
	Episodes int
	Minutes  int
	New      bool
}

type YearFilm struct {
	Film      Item
	At        time.Time
	Precision string
	New       bool
	Again     bool
}

type YearRun struct {
	Days int
	From time.Time
}

type BusiestDay struct {
	Date       time.Time
	Plays      int
	Minutes    int
	Title      Item
	TitlePlays int
}

type YearInReview struct {
	Year      int
	Through   time.Time
	Plays     int
	Episodes  int
	Films     int
	Minutes   int
	Unknown   int
	NewShows  int
	Rewatched int
	Days      []YearDay
	Hours     [24]int
	Shows     []YearShow
	FilmsSeen []YearFilm
	Run       YearRun
	Busiest   *BusiestDay
	First     *Entry
	Latest    *Entry
	Years     []int
	ByYear    []YearTotal
	Breakdowns
}

const AllTime = 0

func Year(ctx context.Context, db *pgxpool.Pool, profileID int64, year int, loc *time.Location, now time.Time) (YearInReview, error) {
	return yearOf(ctx, db, profileID, year, loc, now, nil, false)
}

func yearOf(ctx context.Context, db *pgxpool.Pool, profileID int64, year int, loc *time.Location, now time.Time, skip map[int64]bool, kids bool) (YearInReview, error) {
	all := year == AllTime
	start := time.Date(year, 1, 1, 0, 0, 0, 0, loc)
	end := time.Date(year+1, 1, 1, 0, 0, 0, 0, loc)
	if all {
		start, end = time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC), now.AddDate(0, 0, 1)
	} else if year < 1900 || start.After(now) {
		return YearInReview{}, ErrNotFound
	}
	first := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	through := time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC)
	if all || now.Before(end) {
		local := now.In(loc)
		through = time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	}
	y := YearInReview{Year: year, Through: through}
	if !all {
		y.Days = make([]YearDay, int(through.Sub(first).Hours()/24)+1)
	}

	q := store.New(db)
	years, err := q.PlayYears(ctx, store.PlayYearsParams{ProfileID: profileID, Tz: loc.String()})
	if err != nil {
		return y, err
	}
	for _, n := range years {
		y.Years = append(y.Years, int(n))
	}
	// Plays known only by their date sit at noon UTC, which can fall outside the local year at its edges.
	plays, err := q.YearPlays(ctx, store.YearPlaysParams{ProfileID: profileID, StartAt: start.AddDate(0, 0, -1), EndAt: end.AddDate(0, 0, 1)})
	if err != nil {
		return y, err
	}
	if kids && len(plays) > 0 {
		ids := make([]int64, 0, len(plays))
		for _, p := range plays {
			ids = append(ids, p.TitleID)
		}
		adult, err := q.AdultTitleIDs(ctx, ids)
		if err != nil {
			return y, err
		}
		if skip == nil {
			skip = map[int64]bool{}
		}
		for _, id := range adult {
			skip[id] = true
		}
	}
	if len(skip) > 0 {
		plays = slices.DeleteFunc(plays, func(p store.YearPlaysRow) bool { return skip[p.TitleID] })
	}
	var titleIDs, episodeIDs []int64
	for _, p := range plays {
		titleIDs = append(titleIDs, p.TitleID)
		if p.EpisodeID != nil {
			episodeIDs = append(episodeIDs, *p.EpisodeID)
		}
	}
	c, err := loadCatalogue(ctx, q, profileID, titleIDs, episodeIDs)
	if err != nil {
		return y, err
	}

	shows := map[int64]*YearShow{}
	perDay := map[int]map[int64]int{}
	again := map[int64]bool{}
	byTitle := map[int64]*Slice{}
	byYear := map[int]*YearTotal{}
	for _, p := range plays {
		local := p.WatchedAt.In(loc)
		date := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
		if p.Precision == "day" {
			utc := p.WatchedAt.UTC()
			date = time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)
		}
		day := int(date.Sub(first).Hours() / 24)
		if all {
			if date.After(through) {
				continue
			}
		} else if day < 0 || day >= len(y.Days) {
			continue
		}
		title := c.titles[p.TitleID]
		minutes := 0
		switch {
		case p.DurationSeconds != nil && *p.DurationSeconds > 0:
			minutes = int(math.Round(*p.DurationSeconds / 60))
		case title.RuntimeMinutes != nil:
			minutes = int(*title.RuntimeMinutes)
		}
		isNew := !all && !p.FirstSeen.Before(start)
		if minutes == 0 {
			y.Unknown++
		}

		y.Plays++
		y.Minutes += minutes
		if all {
			t := byYear[date.Year()]
			if t == nil {
				t = &YearTotal{Year: date.Year()}
				byYear[date.Year()] = t
			}
			t.Plays++
			t.Minutes += minutes
		} else {
			d := &y.Days[day]
			d.Plays++
			d.Minutes += minutes
			if !slices.Contains(d.Titles, p.TitleID) {
				d.Titles = append(d.Titles, p.TitleID)
			}
		}
		t := byTitle[p.TitleID]
		if t == nil {
			t = &Slice{}
			byTitle[p.TitleID] = t
		}
		t.Plays++
		t.Minutes += minutes
		if p.Precision == "time" {
			y.Hours[local.Hour()]++
		}
		if p.Again && !again[p.TitleID] {
			again[p.TitleID] = true
			y.Rewatched++
		}
		if !all {
			if perDay[day] == nil {
				perDay[day] = map[int64]int{}
			}
			perDay[day][p.TitleID]++
		}

		entry := &Entry{ID: p.ID, At: p.WatchedAt, Precision: p.Precision, Action: p.Action, Item: c.item(p.TitleID, nil, p.EpisodeID)}
		if y.First == nil {
			y.First = entry
		}
		y.Latest = entry

		if title.Kind == "movie" {
			y.Films++
			y.FilmsSeen = append(y.FilmsSeen, YearFilm{Film: c.item(p.TitleID, nil, nil), At: p.WatchedAt, Precision: p.Precision, New: isNew, Again: p.Again})
			continue
		}
		if p.EpisodeID != nil {
			y.Episodes++
		}
		s := shows[p.TitleID]
		if s == nil {
			s = &YearShow{Show: c.item(p.TitleID, nil, nil), New: isNew}
			shows[p.TitleID] = s
			if isNew {
				y.NewShows++
			}
		}
		if p.EpisodeID != nil {
			s.Episodes++
		}
		s.Minutes += minutes
	}

	for _, s := range shows {
		y.Shows = append(y.Shows, *s)
	}
	slices.SortFunc(y.Shows, func(a, b YearShow) int {
		return cmp.Or(cmp.Compare(b.Episodes, a.Episodes), cmp.Compare(b.Minutes, a.Minutes), cmp.Compare(a.Show.Title.ID, b.Show.Title.ID))
	})
	for _, t := range byYear {
		y.ByYear = append(y.ByYear, *t)
	}
	slices.SortFunc(y.ByYear, func(a, b YearTotal) int { return cmp.Compare(a.Year, b.Year) })
	if y.Breakdowns, err = breakdowns(ctx, q, c, byTitle); err != nil {
		return y, err
	}

	run := YearRun{}
	for i, d := range y.Days {
		if d.Plays == 0 {
			run = YearRun{}
			continue
		}
		if run.Days == 0 {
			run.From = first.AddDate(0, 0, i)
		}
		run.Days++
		if run.Days > y.Run.Days {
			y.Run = run
		}
	}

	busiest := -1
	for i, d := range y.Days {
		if d.Plays > 0 && (busiest < 0 || d.Plays > y.Days[busiest].Plays || d.Plays == y.Days[busiest].Plays && d.Minutes > y.Days[busiest].Minutes) {
			busiest = i
		}
	}
	if busiest >= 0 {
		b := &BusiestDay{Date: first.AddDate(0, 0, busiest), Plays: y.Days[busiest].Plays, Minutes: y.Days[busiest].Minutes}
		var top int64
		for id, n := range perDay[busiest] {
			if n > b.TitlePlays || n == b.TitlePlays && id < top {
				top, b.TitlePlays = id, n
			}
		}
		b.Title = c.item(top, nil, nil)
		y.Busiest = b
	}
	return y, nil
}

func breakdowns(ctx context.Context, q *store.Queries, c catalogue, byTitle map[int64]*Slice) (Breakdowns, error) {
	var b Breakdowns
	if len(byTitle) == 0 {
		return b, nil
	}
	ids := make([]int64, 0, len(byTitle))
	for id := range byTitle {
		ids = append(ids, id)
	}
	facts, err := q.StatsFacts(ctx, ids)
	if err != nil {
		return b, err
	}
	var qids []string
	for _, f := range facts {
		qids = append(qids, f.Studios...)
		qids = append(qids, f.Networks...)
	}
	names := map[string]string{}
	if len(qids) > 0 {
		labels, err := q.ClassLabels(ctx, qids)
		if err != nil {
			return b, err
		}
		for _, l := range labels {
			names[l.Qid] = l.Label
		}
	}
	type bucket map[string]*Slice
	genres, decades, countries, languages, networks, studios := bucket{}, bucket{}, bucket{}, bucket{}, bucket{}, bucket{}
	add := func(into bucket, key, name string, id int64) {
		s := into[key]
		if s == nil {
			s = &Slice{Key: key, Name: name}
			into[key] = s
		}
		t := byTitle[id]
		s.Plays += t.Plays
		s.Minutes += t.Minutes
		s.Titles = append(s.Titles, id)
	}
	for _, f := range facts {
		for _, g := range f.Genres {
			add(genres, g, "", f.ID)
		}
		for _, k := range f.Countries {
			add(countries, k, "", f.ID)
		}
		for _, l := range f.Languages {
			add(languages, l, "", f.ID)
		}
		for _, qid := range f.Studios {
			if name := names[qid]; name != "" {
				add(studios, qid, name, f.ID)
			}
		}
		for _, qid := range f.Networks {
			if name := names[qid]; name != "" {
				add(networks, qid, name, f.ID)
			}
		}
		if year := c.titles[f.ID].Year; year != nil && *year >= 1870 {
			add(decades, strconv.Itoa(int(*year)/10*10)+"s", "", f.ID)
		}
	}
	ranked := func(from bucket) []Slice {
		out := make([]Slice, 0, len(from))
		for _, s := range from {
			slices.SortFunc(s.Titles, func(a, b int64) int {
				x, y := byTitle[a], byTitle[b]
				return cmp.Or(cmp.Compare(y.Minutes, x.Minutes), cmp.Compare(y.Plays, x.Plays), cmp.Compare(a, b))
			})
			out = append(out, *s)
		}
		slices.SortFunc(out, func(a, b Slice) int {
			return cmp.Or(cmp.Compare(b.Minutes, a.Minutes), cmp.Compare(b.Plays, a.Plays), cmp.Compare(a.Key, b.Key))
		})
		return out
	}
	b.Genres, b.Countries, b.Languages = ranked(genres), ranked(countries), ranked(languages)
	b.Networks, b.Studios = ranked(networks), ranked(studios)
	b.Decades = ranked(decades)
	slices.SortFunc(b.Decades, func(a, b Slice) int { return cmp.Compare(a.Key, b.Key) })
	return b, nil
}
