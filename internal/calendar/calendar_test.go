package calendar

import (
	"strings"
	"testing"
	"time"

	"github.com/tethrtv/tethr/internal/core"
)

func TestWrite(t *testing.T) {
	at := time.Date(2026, 12, 15, 22, 0, 0, 0, time.UTC)
	feed := core.CalendarFeed{Profile: "Maya", Events: []core.CalendarEvent{
		{UID: "episode-1@tethr.tv", Show: "QI", Slug: "qi", Season: 24, Number: 6, Date: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), At: &at, Minutes: 30, TVmaze: true},
		{UID: "episode-2@tethr.tv", Show: "Love, Death; Robots", Slug: "love-death-robots", Season: 4, Number: 1, Date: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), Minutes: 15},
	}}
	var b strings.Builder
	if err := Write(&b, feed, "https://tethr.tv/", time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{
		"BEGIN:VCALENDAR\r\n",
		"X-WR-CALNAME:Tethr: Maya\r\n",
		"DTSTART:20261215T220000Z\r\nDTEND:20261215T223000Z\r\n",
		"SUMMARY:QI S24 E6\r\n",
		"URL:https://tethr.tv/shows/qi\r\n",
		"DESCRIPTION:https://tethr.tv/shows/qi\\nAir date from TVmaze.\r\n",
		"DTSTART;VALUE=DATE:20261220\r\nDTEND;VALUE=DATE:20261221\r\nTRANSP:TRANSPARENT\r\n",
		"SUMMARY:Love\\, Death\\; Robots S4 E1\r\n",
		"END:VCALENDAR\r\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("feed is missing %q:\n%s", want, out)
		}
	}
	for _, l := range strings.Split(out, "\r\n") {
		if len(l) > 75 {
			t.Errorf("line longer than 75 octets: %q", l)
		}
	}
}
