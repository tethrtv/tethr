package tvmaze

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ErrNotFound = errors.New("not on tvmaze")
	ErrBadReply = errors.New("unexpected reply from tvmaze")
)

type StatusError struct {
	Path string
	Code int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("tvmaze %s: %d %s", e.Path, e.Code, http.StatusText(e.Code))
}

func (e *StatusError) Busy() bool {
	return e.Code == http.StatusTooManyRequests || e.Code >= 500
}

type Client struct {
	BaseURL   string
	UserAgent string
	HTTP      *http.Client
	Gap       time.Duration

	mu   sync.Mutex
	next time.Time
}

type Episode struct {
	ID      int32
	Season  int32
	Number  *int32
	Kind    string
	AirDate *time.Time
	AirsAt  *time.Time
	Runtime *int32
	BadDate bool
}

func (c *Client) Updates(ctx context.Context) (map[int32]int64, error) {
	var raw map[string]int64
	if err := c.get(ctx, "/updates/shows", &raw); err != nil {
		return nil, err
	}
	out := make(map[int32]int64, len(raw))
	for k, v := range raw {
		id, err := strconv.ParseInt(k, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("tvmaze updates: show id %q: %w", k, err)
		}
		out[int32(id)] = v
	}
	return out, nil
}

func (c *Client) Lookup(ctx context.Context, provider, value string) (int32, error) {
	path := "/lookup/shows?" + url.Values{provider: {value}}.Encode()
	resp, err := c.do(ctx, path, false)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusMovedPermanently && resp.StatusCode != http.StatusFound {
		return 0, &StatusError{Path: path, Code: resp.StatusCode}
	}
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		return 0, fmt.Errorf("tvmaze %s: %w: %w", path, ErrBadReply, err)
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(loc.Path, "/shows/"), 10, 32)
	if err != nil {
		return 0, fmt.Errorf("tvmaze %s: %w: location %q", path, ErrBadReply, loc)
	}
	return int32(id), nil
}

func (c *Client) Episodes(ctx context.Context, show int32) ([]Episode, error) {
	var raw []struct {
		ID       int32  `json:"id"`
		Season   int32  `json:"season"`
		Number   *int32 `json:"number"`
		Type     string `json:"type"`
		AirDate  string `json:"airdate"`
		AirTime  string `json:"airtime"`
		AirStamp string `json:"airstamp"`
		Runtime  *int32 `json:"runtime"`
	}
	if err := c.get(ctx, fmt.Sprintf("/shows/%d/episodes?specials=1", show), &raw); err != nil {
		return nil, err
	}
	out := make([]Episode, 0, len(raw))
	for _, e := range raw {
		ep := Episode{ID: e.ID, Season: e.Season, Number: e.Number, Kind: e.Type, Runtime: e.Runtime}
		if ep.Kind == "" {
			ep.Kind = "regular"
		}
		if e.AirDate != "" {
			if d, err := time.Parse(time.DateOnly, e.AirDate); err == nil {
				ep.AirDate = &d
			} else {
				ep.BadDate = true
			}
		}
		// TVmaze fills airstamp with midday UTC when it only knows the day.
		if e.AirTime != "" && e.AirStamp != "" {
			if at, err := time.Parse(time.RFC3339, e.AirStamp); err == nil {
				at = at.UTC()
				ep.AirsAt = &at
			} else {
				ep.BadDate = true
			}
		}
		out = append(out, ep)
	}
	return out, nil
}

func (c *Client) get(ctx context.Context, path string, v any) error {
	resp, err := c.do(ctx, path, true)
	if err != nil {
		return fmt.Errorf("tvmaze %s: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return &StatusError{Path: path, Code: resp.StatusCode}
	}
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		return fmt.Errorf("tvmaze %s: %w", path, err)
	}
	return nil
}

func (c *Client) do(ctx context.Context, path string, follow bool) (*http.Response, error) {
	base := c.BaseURL
	if base == "" {
		base = "https://api.tvmaze.com"
	}
	client := http.Client{Timeout: 30 * time.Second}
	if c.HTTP != nil {
		client = *c.HTTP
	}
	if !follow {
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	for attempt := 0; ; attempt++ {
		if err := c.wait(ctx); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", c.UserAgent)
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		switch {
		case resp.StatusCode == http.StatusNotFound:
			_ = resp.Body.Close()
			return nil, ErrNotFound
		case resp.StatusCode == http.StatusTooManyRequests && attempt < 3:
			_ = resp.Body.Close()
			if err := sleep(ctx, retryAfter(resp)); err != nil {
				return nil, err
			}
			continue
		}
		return resp, nil
	}
}

func (c *Client) wait(ctx context.Context) error {
	c.mu.Lock()
	now := time.Now()
	at := now
	if c.next.After(now) {
		at = c.next
	}
	c.next = at.Add(c.Gap)
	c.mu.Unlock()
	return sleep(ctx, at.Sub(now))
}

func retryAfter(resp *http.Response) time.Duration {
	if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 && s <= 60 {
		return time.Duration(s) * time.Second
	}
	return 10 * time.Second
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
