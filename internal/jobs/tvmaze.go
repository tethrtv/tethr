package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/tethrtv/tethr/internal/healthcheck"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tethrtv/tethr/internal/core"
	"github.com/tethrtv/tethr/internal/tvmaze"
)

const (
	tvmazeJob     = "tvmaze episodes"
	tvmazeAttempt = "tvmaze episodes attempt"
	tvmazeLookups = 2000
	tvmazeShows   = 5000
)

type TVmaze struct {
	DB     *pgxpool.Pool
	TVmaze *tvmaze.Client
	Log    *slog.Logger
	Ping   *healthcheck.Pinger
}

func (j TVmaze) Run(ctx context.Context) {
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		switch err := j.due(ctx); {
		case err == nil || ctx.Err() != nil:
			j.Ping.Report(ctx, "tvmaze", nil)
		case busy(err):
			j.Log.Warn("tvmaze is busy, copying later", "err", err)
			j.Ping.Busy(ctx, "tvmaze", err)
		default:
			j.Log.Error("copying episodes from tvmaze", "err", err)
			j.Ping.Report(ctx, "tvmaze", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (j TVmaze) due(ctx context.Context) error {
	now := time.Now()
	ran, err := core.JobRanSince(ctx, j.DB, tvmazeJob, now.Add(-23*time.Hour))
	if err != nil || ran {
		return err
	}
	tried, err := core.JobRanSince(ctx, j.DB, tvmazeAttempt, now.Add(-6*time.Hour))
	if err != nil || tried {
		return err
	}
	if err := core.MarkJobRun(ctx, j.DB, tvmazeAttempt); err != nil {
		return err
	}
	return j.Once(ctx)
}

func (j TVmaze) Once(ctx context.Context) error {
	if err := errors.Join(j.lookUp(ctx), j.fetch(ctx)); err != nil {
		return err
	}
	return core.MarkJobRun(ctx, j.DB, tvmazeJob)
}

func (j TVmaze) lookUp(ctx context.Context) error {
	due, err := core.DueTVmazeLookups(ctx, j.DB, tvmazeLookups)
	if err != nil {
		return err
	}
	var found, taken, missing int
	for _, l := range due {
		id, err := j.find(ctx, l)
		if err != nil {
			j.Log.Info("tvmaze lookups stopped", "due", len(due), "found", found, "taken", taken, "missing", missing)
			return fmt.Errorf("looking up title %d on tvmaze: %w", l.TitleID, err)
		}
		added, err := core.SaveTVmazeLookup(ctx, j.DB, l.TitleID, id)
		if err != nil {
			return err
		}
		switch {
		case id == 0:
			missing++
		case added:
			found++
		default:
			taken++
			j.Log.Info("tvmaze id already held by another title", "title", l.TitleID, "tvmaze", id)
		}
	}
	j.Log.Info("looked up shows on tvmaze", "due", len(due), "found", found, "taken", taken, "missing", missing)
	return nil
}

func (j TVmaze) find(ctx context.Context, l core.TVmazeLookup) (int32, error) {
	tries := [][2]string{{"thetvdb", l.TVDB}, {"imdb", l.IMDb}}
	for _, try := range tries {
		if try[1] == "" || try[0] == "imdb" && !strings.HasPrefix(try[1], "tt") {
			continue
		}
		id, err := j.TVmaze.Lookup(ctx, try[0], try[1])
		var status *tvmaze.StatusError
		switch {
		case errors.Is(err, tvmaze.ErrNotFound):
			continue
		case errors.Is(err, tvmaze.ErrBadReply), errors.As(err, &status) && !status.Busy():
			j.Log.Warn("tvmaze lookup failed, treated as not found", "title", l.TitleID, "provider", try[0], "value", try[1], "err", err)
			continue
		}
		return id, err
	}
	return 0, nil
}

func (j TVmaze) fetch(ctx context.Context) error {
	updates, err := j.TVmaze.Updates(ctx)
	if err != nil {
		return err
	}
	due, err := core.DueTVmazeShows(ctx, j.DB, updates, tvmazeShows)
	if err != nil {
		return err
	}
	var saved, missing, episodes, badDates int
	for _, show := range due {
		eps, err := j.TVmaze.Episodes(ctx, show.ID)
		if errors.Is(err, tvmaze.ErrNotFound) {
			missing++
			j.Log.Warn("tvmaze listed a show it then couldn't find, trying again next night", "tvmaze", show.ID)
			continue
		}
		if err != nil {
			j.Log.Info("tvmaze episodes stopped", "due", len(due), "saved", saved, "missing", missing, "episodes", episodes, "bad dates", badDates)
			return fmt.Errorf("fetching tvmaze show %d: %w", show.ID, err)
		}
		for _, e := range eps {
			if e.BadDate {
				badDates++
			}
		}
		if err := core.SaveTVmazeEpisodes(ctx, j.DB, show, episodeRows(eps)); err != nil {
			return fmt.Errorf("saving tvmaze show %d: %w", show.ID, err)
		}
		saved++
		episodes += len(eps)
	}
	j.Log.Info("copied episodes from tvmaze", "listed", len(updates), "due", len(due), "saved", saved, "missing", missing, "episodes", episodes, "bad dates", badDates)
	return nil
}

func episodeRows(eps []tvmaze.Episode) []core.TVmazeEpisode {
	out := make([]core.TVmazeEpisode, 0, len(eps))
	for _, e := range eps {
		out = append(out, core.TVmazeEpisode{ID: e.ID, Season: e.Season, Number: e.Number, Kind: e.Kind, AirDate: e.AirDate, AirsAt: e.AirsAt, Runtime: e.Runtime})
	}
	return out
}

func busy(err error) bool {
	var status *tvmaze.StatusError
	var timeout interface{ Timeout() bool }
	return errors.As(err, &status) && status.Busy() || errors.As(err, &timeout) && timeout.Timeout()
}
