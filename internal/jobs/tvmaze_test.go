package jobs

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tethrtv/tethr/internal/core"
	"github.com/tethrtv/tethr/internal/dbtest"
	"github.com/tethrtv/tethr/internal/tvmaze"
)

func TestTVmazeNight(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	if _, err := db.Exec(ctx, `
INSERT INTO titles (id, kind, slug) SELECT n, 'show', 't-' || n FROM nextval('catalogue_id') AS n;
INSERT INTO external_ids (title_id, provider, value, source) SELECT max(id), 'tvdb', '81189', 'app' FROM titles;
INSERT INTO titles (id, kind, slug) SELECT n, 'show', 't-' || n FROM nextval('catalogue_id') AS n;
INSERT INTO external_ids (title_id, provider, value, source) SELECT max(id), 'imdb', 'tt0000002', 'app' FROM titles;
INSERT INTO titles (id, kind, slug) SELECT n, 'show', 't-' || n FROM nextval('catalogue_id') AS n;
INSERT INTO external_ids (title_id, provider, value, source) SELECT max(id), 'tvdb', 'odd', 'app' FROM titles;
INSERT INTO titles (id, kind, slug) SELECT n, 'show', 't-' || n FROM nextval('catalogue_id') AS n;
INSERT INTO external_ids (title_id, provider, value, source) SELECT max(id), 'tvmaze', '82', 'wikidata' FROM titles;
INSERT INTO titles (id, kind, slug) SELECT n, 'show', 't-' || n FROM nextval('catalogue_id') AS n;
INSERT INTO external_ids (title_id, provider, value, source) SELECT max(id), 'tvmaze', '404', 'wikidata' FROM titles`); err != nil {
		t.Fatal(err)
	}

	var fetches atomic.Int32
	var down atomic.Bool
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/shows/") {
			fetches.Add(1)
		}
		if down.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		switch r.URL.Path + "?" + r.URL.RawQuery {
		case "/lookup/shows?thetvdb=81189":
			w.Header().Set("Location", "https://api.tvmaze.com/shows/169")
			w.WriteHeader(http.StatusMovedPermanently)
		case "/lookup/shows?thetvdb=odd":
			w.WriteHeader(http.StatusBadRequest)
		case "/lookup/shows?imdb=tt0000002":
			http.NotFound(w, r)
		case "/updates/shows?":
			_, _ = w.Write([]byte(`{"82":10,"169":20,"404":30,"5":40}`))
		case "/shows/82/episodes?specials=1":
			_, _ = w.Write([]byte(`[{"id":1,"season":1,"number":1,"type":"regular","airdate":"2011-04-17","airtime":"21:00","airstamp":"2011-04-18T01:00:00+00:00","runtime":60}]`))
		case "/shows/169/episodes?specials=1":
			_, _ = w.Write([]byte(`[{"id":2,"season":1,"number":1,"type":"regular","airdate":"2008-01-20","airtime":"22:00","airstamp":"2008-01-21T03:00:00+00:00","runtime":47},
				{"id":3,"season":1,"number":2,"type":"regular","airdate":"2008-01-27","airtime":"22:00","airstamp":"2008-01-28T03:00:00+00:00","runtime":46}]`))
		case "/shows/404/episodes?specials=1":
			http.NotFound(w, r)
		default:
			t.Errorf("unexpected request %s", r.URL)
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer fake.Close()

	j := TVmaze{DB: db, TVmaze: &tvmaze.Client{BaseURL: fake.URL}, Log: slog.New(slog.DiscardHandler)}
	if err := j.Once(ctx); err != nil {
		t.Fatal(err)
	}
	var lookups int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM tvmaze_lookups`).Scan(&lookups); err != nil || lookups != 3 {
		t.Errorf("%d lookups recorded, want all 3 including the one tvmaze refused: %v", lookups, err)
	}
	var shows, episodes int
	if err := db.QueryRow(ctx, `SELECT (SELECT count(*) FROM tvmaze_shows), (SELECT count(*) FROM tvmaze_episodes)`).Scan(&shows, &episodes); err != nil {
		t.Fatal(err)
	}
	if shows != 2 || episodes != 3 {
		t.Errorf("stored %d shows and %d episodes, want the looked-up show and the linked one, with 3 episodes", shows, episodes)
	}
	if ran, err := core.JobRanSince(ctx, db, tvmazeJob, time.Time{}); err != nil || !ran {
		t.Errorf("job not marked as run: %v", err)
	}

	before := fetches.Load()
	if err := j.Once(ctx); err != nil {
		t.Fatal(err)
	}
	if fetches.Load()-before != 1 {
		t.Errorf("fetched %d shows again, want only the one tvmaze couldn't find", fetches.Load()-before)
	}

	if _, err := db.Exec(ctx, `DELETE FROM job_runs; DELETE FROM tvmaze_shows`); err != nil {
		t.Fatal(err)
	}
	down.Store(true)
	if err := j.Once(ctx); err == nil {
		t.Error("want an error when tvmaze is down")
	}
	if ran, err := core.JobRanSince(ctx, db, tvmazeJob, time.Time{}); err != nil || ran {
		t.Errorf("a failed night was marked as run: %v", err)
	}
}
