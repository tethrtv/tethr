package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/tethrtv/tethr/internal/healthcheck"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tethrtv/tethr/internal/core"
)

type Cleanup struct {
	DB   *pgxpool.Pool
	Log  *slog.Logger
	Ping *healthcheck.Pinger
}

func (c Cleanup) Run(ctx context.Context) {
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		var failed error
		if err := core.PruneAuditLog(ctx, c.DB); err != nil && ctx.Err() == nil {
			c.Log.Error("pruning the audit log", "err", err)
			failed = errors.Join(failed, err)
		}
		if err := core.PruneHeldPlays(ctx, c.DB); err != nil && ctx.Err() == nil {
			c.Log.Error("pruning held plays", "err", err)
			failed = errors.Join(failed, err)
		}
		if err := core.PruneReports(ctx, c.DB); err != nil && ctx.Err() == nil {
			c.Log.Error("pruning reports", "err", err)
			failed = errors.Join(failed, err)
		}
		if err := core.PruneReview(ctx, c.DB); err != nil && ctx.Err() == nil {
			c.Log.Error("pruning the review list", "err", err)
			failed = errors.Join(failed, err)
		}
		if err := core.PruneSignUps(ctx, c.DB); err != nil && ctx.Err() == nil {
			c.Log.Error("pruning unconfirmed sign-ups", "err", err)
			failed = errors.Join(failed, err)
		}
		c.Ping.Report(ctx, "cleanup", failed)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
