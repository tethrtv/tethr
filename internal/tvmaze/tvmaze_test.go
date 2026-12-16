package tvmaze

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestEpisodes(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/shows/169/episodes" || r.URL.Query().Get("specials") != "1" || r.Header.Get("User-Agent") != "Tethr/test" {
			t.Errorf("unexpected request %s %q", r.URL, r.Header.Get("User-Agent"))
		}
		_, _ = w.Write([]byte(`[
			{"id":1,"season":1,"number":1,"type":"regular","airdate":"2011-04-17","airtime":"21:00","airstamp":"2011-04-18T01:00:00+00:00","runtime":60},
			{"id":2,"season":1,"number":2,"type":"regular","airdate":"2026-03-04","airtime":"","airstamp":"2026-03-04T12:00:00+00:00","runtime":null},
			{"id":3,"season":1,"number":null,"type":"significant_special","airdate":"","airtime":"","airstamp":null,"runtime":45},
			{"id":4,"season":1,"number":3,"type":"regular","airdate":"2026-13-40","airtime":"21:00","airstamp":"soon","runtime":null},
			{"id":5,"season":1,"number":4,"type":"regular","airdate":"","airtime":"20:30","airstamp":null,"runtime":null}
		]`))
	}))
	defer fake.Close()
	c := &Client{BaseURL: fake.URL, UserAgent: "Tethr/test"}
	eps, err := c.Episodes(context.Background(), 169)
	if err != nil {
		t.Fatal(err)
	}
	if len(eps) != 5 {
		t.Fatalf("got %d episodes, want 5", len(eps))
	}
	if eps[3].AirDate != nil || eps[3].AirsAt != nil || !eps[3].BadDate || eps[0].BadDate || eps[1].BadDate || eps[2].BadDate || eps[4].BadDate || eps[4].AirsAt != nil {
		t.Errorf("only the unreadable dates should be flagged: %+v", eps)
	}
	first, streamed, special := eps[0], eps[1], eps[2]
	if first.AirsAt == nil || !first.AirsAt.Equal(time.Date(2011, 4, 18, 1, 0, 0, 0, time.UTC)) || *first.Number != 1 || *first.Runtime != 60 {
		t.Errorf("first episode = %+v", first)
	}
	if streamed.AirsAt != nil || streamed.AirDate == nil || streamed.AirDate.Format(time.DateOnly) != "2026-03-04" || streamed.Runtime != nil {
		t.Errorf("an episode with no air time = %+v, want a day and no time", streamed)
	}
	if special.Number != nil || special.AirDate != nil || special.Kind != "significant_special" {
		t.Errorf("special = %+v", special)
	}
}

func TestLookup(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("thetvdb") {
		case "81189":
			w.Header().Set("Location", "https://api.tvmaze.com/shows/169")
			w.WriteHeader(http.StatusMovedPermanently)
		case "1":
			http.NotFound(w, r)
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	}))
	defer fake.Close()
	c := &Client{BaseURL: fake.URL}
	if id, err := c.Lookup(context.Background(), "thetvdb", "81189"); err != nil || id != 169 {
		t.Errorf("lookup = %d, %v, want 169", id, err)
	}
	if _, err := c.Lookup(context.Background(), "thetvdb", "1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing lookup err = %v, want ErrNotFound", err)
	}
}

func TestUpdates(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"1":1631010933,"169":1700000000}`))
	}))
	defer fake.Close()
	got, err := (&Client{BaseURL: fake.URL}).Updates(context.Background())
	if err != nil || len(got) != 2 || got[169] != 1700000000 {
		t.Errorf("updates = %v, %v", got, err)
	}
}

func TestBusyIsRetriedAndCallsAreSpaced(t *testing.T) {
	var calls atomic.Int32
	var last atomic.Int64
	var tooClose atomic.Bool
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		now := time.Now().UnixNano()
		if prev := last.Swap(now); prev != 0 && time.Duration(now-prev) < 40*time.Millisecond {
			tooClose.Store(true)
		}
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer fake.Close()
	c := &Client{BaseURL: fake.URL, Gap: 50 * time.Millisecond}
	for range 3 {
		if _, err := c.Updates(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 4 || tooClose.Load() {
		t.Errorf("%d calls, any too close together: %v; want 4 spaced calls", calls.Load(), tooClose.Load())
	}
}

func TestServerErrorIsReturned(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer fake.Close()
	if _, err := (&Client{BaseURL: fake.URL}).Episodes(context.Background(), 1); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want a bad gateway error", err)
	}
}
