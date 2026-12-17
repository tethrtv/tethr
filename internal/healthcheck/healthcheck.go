package healthcheck

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	every    = 10 * time.Minute
	retry    = time.Minute
	busyFor  = 2 * time.Hour
	maxBody  = 300
	sendTime = 5 * time.Second
)

type Pinger struct {
	Key     string
	BaseURL string
	Client  *http.Client
	Log     *slog.Logger

	mu     sync.Mutex
	checks map[string]*check
}

type check struct {
	sent      time.Time
	failing   bool
	failures  int
	busySince time.Time
}

func (p *Pinger) Report(ctx context.Context, slug string, err error) {
	p.ReportAfter(ctx, slug, err, 1)
}

func (p *Pinger) ReportAfter(ctx context.Context, slug string, err error, failures int) {
	if p == nil || p.Key == "" || ctx.Err() != nil {
		return
	}
	p.mu.Lock()
	c := p.check(slug)
	c.busySince = time.Time{}
	if err == nil {
		c.failures = 0
	} else {
		c.failures++
	}
	inARow := c.failures
	p.mu.Unlock()
	if err != nil && inARow < failures {
		return
	}
	p.send(ctx, slug, err)
}

func (p *Pinger) Busy(ctx context.Context, slug string, err error) {
	if p == nil || p.Key == "" || ctx.Err() != nil {
		return
	}
	now := time.Now()
	p.mu.Lock()
	c := p.check(slug)
	if c.busySince.IsZero() {
		c.busySince = now
	}
	since := c.busySince
	p.mu.Unlock()
	if now.Sub(since) >= busyFor {
		p.send(ctx, slug, errors.New("busy for over two hours: "+err.Error()))
	}
}

func (p *Pinger) check(slug string) *check {
	if p.checks == nil {
		p.checks = map[string]*check{}
	}
	c := p.checks[slug]
	if c == nil {
		c = &check{}
		p.checks[slug] = c
	}
	return c
}

func (p *Pinger) send(ctx context.Context, slug string, err error) {
	now := time.Now()
	failed := err != nil
	p.mu.Lock()
	c := p.check(slug)
	due := failed != c.failing || now.Sub(c.sent) >= every
	if due {
		c.sent, c.failing = now, failed
	}
	p.mu.Unlock()
	if !due {
		return
	}
	path, body := "", ""
	if failed {
		path, body = "/fail", firstLine(err.Error())
	}
	if sendErr := p.post(ctx, slug+path, body); sendErr != nil {
		p.mu.Lock()
		c.sent = now.Add(retry - every)
		p.mu.Unlock()
		p.Log.Warn("pinging healthchecks", "check", slug, "err", sendErr)
	}
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	if len(s) > maxBody {
		s = s[:maxBody]
	}
	return s
}

func (p *Pinger) post(ctx context.Context, path, body string) error {
	ctx, cancel := context.WithTimeout(ctx, sendTime)
	defer cancel()
	base := p.BaseURL
	if base == "" {
		base = "https://hc-ping.com"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/"+p.Key+"/"+path+"?create=1", strings.NewReader(body))
	if err != nil {
		return errors.New("building the request")
	}
	client := p.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		// The URL holds the ping key, so only the cause goes in the log.
		var ue *url.Error
		if errors.As(err, &ue) {
			return ue.Err
		}
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		return errors.New("healthchecks answered " + resp.Status)
	}
	return nil
}
