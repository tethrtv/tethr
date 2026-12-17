package healthcheck

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func recorder(t *testing.T, status int) (*Pinger, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, strings.TrimSpace(r.URL.Path+" "+string(body)))
		mu.Unlock()
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return &Pinger{Key: "key", BaseURL: srv.URL, Log: slog.New(slog.DiscardHandler)}, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), got...)
	}
}

func TestReport(t *testing.T) {
	p, got := recorder(t, http.StatusOK)
	ctx := context.Background()
	p.Report(ctx, "tvmaze", nil)
	p.Report(ctx, "tvmaze", nil)
	p.Report(ctx, "tvmaze", errors.New("tvmaze answered 500\nwith more"))
	p.Report(ctx, "tvmaze", errors.New("tvmaze answered 500"))
	p.Report(ctx, "tvmaze", nil)
	p.Report(ctx, "outlines", nil)
	want := "/key/tvmaze\n/key/tvmaze/fail tvmaze answered 500\n/key/tvmaze\n/key/outlines"
	if g := strings.Join(got(), "\n"); g != want {
		t.Errorf("pings =\n%s\nwant\n%s", g, want)
	}
}

func TestReportAfter(t *testing.T) {
	p, got := recorder(t, http.StatusOK)
	ctx := context.Background()
	oops := errors.New("wikidata answered 502")
	p.ReportAfter(ctx, "feed", oops, 3)
	p.ReportAfter(ctx, "feed", nil, 3)
	p.ReportAfter(ctx, "feed", oops, 3)
	p.ReportAfter(ctx, "feed", oops, 3)
	p.ReportAfter(ctx, "feed", oops, 3)
	want := "/key/feed\n/key/feed/fail wikidata answered 502"
	if g := strings.Join(got(), "\n"); g != want {
		t.Errorf("pings =\n%s\nwant\n%s", g, want)
	}
}

func TestBusy(t *testing.T) {
	p, got := recorder(t, http.StatusOK)
	ctx := context.Background()
	p.Busy(ctx, "tvmaze", errors.New("timeout"))
	if len(got()) != 0 {
		t.Fatalf("busy once = %v", got())
	}
	p.checks["tvmaze"].busySince = time.Now().Add(-3 * time.Hour)
	p.Busy(ctx, "tvmaze", errors.New("timeout"))
	if g := got(); len(g) != 1 || g[0] != "/key/tvmaze/fail busy for over two hours: timeout" {
		t.Errorf("busy for hours = %v", g)
	}
}

func TestReportWithoutKey(t *testing.T) {
	var p *Pinger
	p.Report(context.Background(), "tvmaze", nil)
	p.Busy(context.Background(), "tvmaze", errors.New("x"))
	(&Pinger{}).Report(context.Background(), "tvmaze", errors.New("x"))
}

func TestReportWhenHealthchecksIsDown(t *testing.T) {
	p, got := recorder(t, http.StatusServiceUnavailable)
	p.Report(context.Background(), "tvmaze", nil)
	p.Report(context.Background(), "tvmaze", nil)
	if len(got()) != 1 {
		t.Errorf("a failed ping is tried again at once: %v", got())
	}
	p.checks["tvmaze"].sent = time.Now().Add(-every)
	p.Report(context.Background(), "tvmaze", nil)
	if len(got()) != 2 {
		t.Errorf("a failed ping isn't tried again later: %v", got())
	}
}

func TestTheKeyStaysOutOfErrors(t *testing.T) {
	p := &Pinger{Key: "secret-key", BaseURL: "http://127.0.0.1:1"}
	err := p.post(context.Background(), "tvmaze", "")
	if err == nil || strings.Contains(err.Error(), "secret-key") {
		t.Errorf("error = %v", err)
	}
}
