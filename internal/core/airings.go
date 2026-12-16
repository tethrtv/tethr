package core

import (
	"context"
	"time"

	"github.com/tethrtv/tethr/internal/store"
)

type Airing struct {
	OrderedEpisode
	Date     *time.Time
	At       *time.Time
	Runtime  *int32
	TVmazeID int32
	// TVmaze can list an episode before it has a date, so a match doesn't always mean the date is TVmaze's.
	FromTVmaze bool
}

// Streaming and broadcast releases of one episode can be weeks apart; a gap of months means the numbering differs.
const (
	sameEpisodeDays = 60
	closeDays       = 3
)

func airings(ctx context.Context, q *store.Queries, showIDs []int64, episodes map[int64][]OrderedEpisode) (map[int64][]Airing, error) {
	rows, err := q.TVmazeAirings(ctx, showIDs)
	if err != nil {
		return nil, err
	}
	maze := map[int64][]store.TVmazeAiringsRow{}
	for _, r := range rows {
		maze[r.TitleID] = append(maze[r.TitleID], r)
	}
	out := make(map[int64][]Airing, len(showIDs))
	for _, id := range showIDs {
		out[id] = matchAirings(episodes[id], maze[id])
	}
	return out, nil
}

func matchAirings(ours []OrderedEpisode, theirs []store.TVmazeAiringsRow) []Airing {
	type slot struct{ season, number int32 }
	bySlot := map[slot]int{}
	byDate := map[time.Time][]int{}
	for i, m := range theirs {
		bySlot[slot{m.Season, m.Number}] = i
		if m.Airdate != nil {
			byDate[*m.Airdate] = append(byDate[*m.Airdate], i)
		}
	}
	used := make([]bool, len(theirs))
	matched := make([]int, len(ours))
	ourSlots := map[slot]bool{}
	for k, e := range ours {
		matched[k] = -1
		ourSlots[slot{e.SeasonNumber, e.EpisodeNumber}] = true
		i, ok := bySlot[slot{e.SeasonNumber, e.EpisodeNumber}]
		if ok && !used[i] && (e.FirstAired == nil || theirs[i].Airdate == nil || daysApart(*e.FirstAired, *theirs[i].Airdate) <= closeDays ||
			daysApart(*e.FirstAired, *theirs[i].Airdate) <= sameEpisodeDays && !otherNear(byDate, i, *e.FirstAired)) {
			used[i] = true
			matched[k] = i
		}
	}
	for k, e := range ours {
		if matched[k] >= 0 || e.FirstAired == nil {
			continue
		}
	near:
		for _, d := range []int{0, -1, 1} {
			for _, i := range byDate[e.FirstAired.AddDate(0, 0, d)] {
				if !used[i] {
					used[i] = true
					matched[k] = i
					break near
				}
			}
		}
	}

	out := make([]Airing, 0, len(ours)+len(theirs))
	for k, e := range ours {
		a := Airing{OrderedEpisode: e, Date: e.FirstAired}
		if i := matched[k]; i >= 0 {
			m := theirs[i]
			a.TVmazeID = m.ID
			if m.Airdate != nil {
				a.Date, a.At, a.Runtime, a.FromTVmaze = m.Airdate, m.AirsAt, m.RuntimeMinutes, true
			}
		}
		out = append(out, a)
	}
	for i, m := range theirs {
		if used[i] || m.Airdate == nil || ourSlots[slot{m.Season, m.Number}] {
			continue
		}
		e := OrderedEpisode{Episode: store.Episode{SeasonNumber: m.Season, EpisodeNumber: m.Number, FirstAired: m.Airdate}, Season: m.Season, Number: m.Number}
		out = append(out, Airing{OrderedEpisode: e, Date: m.Airdate, At: m.AirsAt, Runtime: m.RuntimeMinutes, TVmazeID: m.ID, FromTVmaze: true})
	}
	return out
}

func otherNear(byDate map[time.Time][]int, except int, day time.Time) bool {
	for _, d := range []int{0, -1, 1} {
		for _, i := range byDate[day.AddDate(0, 0, d)] {
			if i != except {
				return true
			}
		}
	}
	return false
}

func daysApart(a, b time.Time) int {
	d := int(a.Sub(b).Hours() / 24)
	if d < 0 {
		return -d
	}
	return d
}
