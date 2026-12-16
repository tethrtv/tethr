package core

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/tethrtv/tethr/internal/store"
)

func TestMatchAirings(t *testing.T) {
	day := func(s string) *time.Time {
		d, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return &d
	}
	at := func(s string) *time.Time {
		d, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return &d
	}
	ours := func(id int64, season, number int32, aired string) OrderedEpisode {
		e := OrderedEpisode{Episode: store.Episode{ID: id, SeasonNumber: season, EpisodeNumber: number}, Season: season, Number: number}
		if aired != "" {
			e.FirstAired = day(aired)
		}
		return e
	}
	theirs := func(id, season, number int32, aired string, airs *time.Time) store.TVmazeAiringsRow {
		return store.TVmazeAiringsRow{ID: id, Season: season, Number: number, Airdate: day(aired), AirsAt: airs}
	}
	show := func(as []Airing) string {
		var out []string
		for _, a := range as {
			s := fmt.Sprintf("%d:S%dE%d %s", a.ID, a.Season, a.Number, a.Date.Format(time.DateOnly))
			if a.At != nil {
				s += " " + a.At.UTC().Format("15:04")
			}
			if a.TVmazeID != 0 {
				s += fmt.Sprintf(" m%d", a.TVmazeID)
				if !a.FromTVmaze {
					s += " tmdb"
				}
			}
			out = append(out, s)
		}
		return strings.Join(out, ", ")
	}

	cases := []struct {
		name   string
		ours   []OrderedEpisode
		theirs []store.TVmazeAiringsRow
		want   string
	}{
		{
			"same numbers add the time and a newer episode",
			[]OrderedEpisode{ours(1, 1, 1, "2026-03-04"), ours(2, 1, 2, "")},
			[]store.TVmazeAiringsRow{theirs(11, 1, 1, "2026-03-04", at("2026-03-05T02:00:00Z")), theirs(12, 1, 2, "2026-03-11", nil), theirs(13, 1, 3, "2026-03-18", nil)},
			"1:S1E1 2026-03-04 02:00 m11, 2:S1E2 2026-03-11 m12, 0:S1E3 2026-03-18 m13",
		},
		{
			"an earlier streaming release is still the same episode",
			[]OrderedEpisode{ours(1, 11, 1, "2021-08-22")},
			[]store.TVmazeAiringsRow{theirs(11, 11, 1, "2021-08-15", nil)},
			"1:S11E1 2021-08-15 m11",
		},
		{
			"a show numbered by year matches on the day",
			[]OrderedEpisode{ours(1, 40, 10, "2026-12-15"), ours(2, 40, 11, "2026-12-16")},
			[]store.TVmazeAiringsRow{theirs(11, 2026, 199, "2026-12-15", at("2026-12-15T19:30:00Z")), theirs(12, 2026, 200, "2026-12-16", nil)},
			"1:S40E10 2026-12-15 19:30 m11, 2:S40E11 2026-12-16 m12",
		},
		{
			"the same number years apart is a different episode",
			[]OrderedEpisode{ours(1, 8, 1, "2026-08-03")},
			[]store.TVmazeAiringsRow{theirs(11, 8, 1, "2010-06-24", nil), theirs(12, 11, 1, "2026-08-03", at("2026-08-04T01:00:00Z"))},
			"1:S8E1 2026-08-03 01:00 m12",
		},
		{
			"a tvmaze episode with no date leaves ours alone",
			[]OrderedEpisode{ours(1, 2, 1, "2026-04-01")},
			[]store.TVmazeAiringsRow{{ID: 11, Season: 2, Number: 1}},
			"1:S2E1 2026-04-01 m11 tmdb",
		},
		{
			"a premiere tvmaze splits in two shifts the numbers",
			[]OrderedEpisode{ours(1, 2, 1, "2027-01-05"), ours(2, 2, 2, "2027-01-12")},
			[]store.TVmazeAiringsRow{theirs(11, 2, 1, "2027-01-05", nil), theirs(12, 2, 2, "2027-01-05", nil), theirs(13, 2, 3, "2027-01-12", nil)},
			"1:S2E1 2027-01-05 m11, 2:S2E2 2027-01-12 m13",
		},
		{
			"no tvmaze data keeps our dates",
			[]OrderedEpisode{ours(1, 1, 1, "2026-03-04")},
			nil,
			"1:S1E1 2026-03-04",
		},
	}
	for _, c := range cases {
		if got := show(matchAirings(c.ours, c.theirs)); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
}
