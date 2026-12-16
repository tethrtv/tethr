package calendar

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tethrtv/tethr/internal/core"
)

type Server struct {
	DB     *pgxpool.Pool
	AppURL string
	Log    *slog.Logger
}

func (s *Server) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /calendar/{file}", s.feed)
}

func (s *Server) feed(w http.ResponseWriter, r *http.Request) {
	token, ok := strings.CutSuffix(r.PathValue("file"), ".ics")
	if !ok || token == "" {
		http.NotFound(w, r)
		return
	}
	feed, err := core.Calendar(r.Context(), s.DB, token)
	if errors.Is(err, core.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.Log.Error("building a calendar feed", "err", err)
		http.Error(w, "Something went wrong.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	if err := Write(w, feed, s.AppURL, time.Now()); err != nil {
		s.Log.Warn("writing a calendar feed", "err", err)
	}
}

func Write(w io.Writer, feed core.CalendarFeed, appURL string, now time.Time) error {
	var b strings.Builder
	line := func(s string) {
		for len(s) > 74 {
			cut := 74
			for cut > 0 && !utf8Start(s[cut]) {
				cut--
			}
			b.WriteString(s[:cut] + "\r\n ")
			s = s[cut:]
		}
		b.WriteString(s + "\r\n")
	}
	stamp := now.UTC().Format("20060102T150405Z")
	line("BEGIN:VCALENDAR")
	line("VERSION:2.0")
	line("PRODID:-//Tethr//Upcoming episodes//EN")
	line("CALSCALE:GREGORIAN")
	line("METHOD:PUBLISH")
	line("X-WR-CALNAME:" + text("Tethr: "+feed.Profile))
	line("X-WR-CALDESC:" + text("Episodes of the shows you watch, from Tethr. Air dates and times from TVmaze (tvmaze.com) where it has the show."))
	line("REFRESH-INTERVAL;VALUE=DURATION:PT6H")
	line("X-PUBLISHED-TTL:PT6H")
	for _, e := range feed.Events {
		line("BEGIN:VEVENT")
		line("UID:" + e.UID)
		line("DTSTAMP:" + stamp)
		if e.At != nil {
			line("DTSTART:" + e.At.UTC().Format("20060102T150405Z"))
			line("DTEND:" + e.At.UTC().Add(time.Duration(e.Minutes)*time.Minute).Format("20060102T150405Z"))
		} else {
			line("DTSTART;VALUE=DATE:" + e.Date.Format("20060102"))
			line("DTEND;VALUE=DATE:" + e.Date.AddDate(0, 0, 1).Format("20060102"))
			line("TRANSP:TRANSPARENT")
		}
		line("SUMMARY:" + text(fmt.Sprintf("%s S%d E%d", e.Show, e.Season, e.Number)))
		link := strings.TrimRight(appURL, "/") + "/shows/" + e.Slug
		line("URL:" + link)
		desc := link
		if e.TVmaze {
			desc += "\nAir date from TVmaze."
		}
		line("DESCRIPTION:" + text(desc))
		line("END:VEVENT")
	}
	line("END:VCALENDAR")
	_, err := io.WriteString(w, b.String())
	return err
}

func text(s string) string {
	return strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`).Replace(s)
}

func utf8Start(c byte) bool {
	return c&0xC0 != 0x80
}
