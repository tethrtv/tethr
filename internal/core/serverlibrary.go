package core

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tethrtv/tethr/internal/store"
)

type ServerCopy struct {
	Ref  Ref
	Copy CopyChanges
}

type ServerLibrary struct {
	Kind   string
	Secret string
	Sync   string
	Items  []ServerCopy
	Start  bool
	Done   bool
	Total  int
}

var (
	ErrSnapshotShort = errors.New("the snapshot is missing items")
	ErrSnapshotEmpty = errors.New("the snapshot is empty but the server had copies")
)

type ServerLibraryResult struct {
	Server   int64
	Added    int
	Kept     int
	NotFound int
	Removed  int64
	Stale    bool
	Finished bool
}

func SyncServerLibrary(ctx context.Context, db *pgxpool.Pool, in ServerLibrary) (ServerLibraryResult, error) {
	var result ServerLibraryResult
	changed := false
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		q := store.New(tx)
		server, err := q.LockMediaServerBySecret(ctx, store.LockMediaServerBySecretParams{SecretHash: hash(in.Secret), Kind: in.Kind})
		if err != nil {
			return notFound(err)
		}
		result.Server = server.ID
		household, err := q.ServerHousehold(ctx, server.ID)
		if err != nil {
			return err
		}
		switch {
		case in.Start:
			if err := q.BeginServerLibrary(ctx, store.BeginServerLibraryParams{ID: server.ID, Sync: in.Sync}); err != nil {
				return err
			}
		case deref(server.LibrarySync) != in.Sync:
			result.Stale = true
			return nil
		}
		if !in.Done {
			if _, err := q.CountServerLibrary(ctx, store.CountServerLibraryParams{ID: server.ID, Items: int32(len(in.Items))}); err != nil {
				return err
			}
		}
		for _, item := range in.Items {
			if item.Ref.Kind != "movie" && item.Ref.Kind != "episode" {
				result.NotFound++
				continue
			}
			r, err := resolve(ctx, q, item.Ref, true)
			if errors.Is(err, ErrNotFound) {
				result.NotFound++
				continue
			}
			if err != nil {
				return err
			}
			c := appCopy(item.Copy)
			synced, err := q.SyncServerCopy(ctx, store.SyncServerCopyParams{
				HouseholdID: household, TitleID: r.title.ID, EpisodeID: r.episodeID(), MediaType: c.Media,
				Resolution: optional(c.Resolution), Hdr: optional(c.HDR), Audio: optional(c.Audio),
				AudioChannels: optional(c.Channels), Is3d: c.Is3D, ServerID: &server.ID,
			})
			if err != nil {
				return err
			}
			changed = changed || synced.Changed
			if synced.Inserted {
				result.Added++
			} else {
				result.Kept++
			}
		}
		if in.Done {
			received, err := q.CountServerLibrary(ctx, store.CountServerLibraryParams{ID: server.ID, Items: int32(len(in.Items))})
			if err != nil {
				return err
			}
			if int(received) != in.Total {
				return ErrSnapshotShort
			}
			if in.Total == 0 {
				had, err := q.ServerCopyCount(ctx, &server.ID)
				if err != nil {
					return err
				}
				if had > 0 {
					return ErrSnapshotEmpty
				}
			}
			if result.Removed, err = q.DropUnseenServerCopies(ctx, store.DropUnseenServerCopiesParams{ID: server.ID, Sync: in.Sync}); err != nil {
				return err
			}
			finished, err := q.FinishServerLibrary(ctx, store.FinishServerLibraryParams{ID: server.ID, Sync: in.Sync})
			if err != nil {
				return err
			}
			result.Finished = finished > 0
		}
		if !changed && result.Removed == 0 {
			return nil
		}
		return markHouseholdCollected(ctx, q, household)
	})
	return result, err
}

func markHouseholdCollected(ctx context.Context, q *store.Queries, household int64) error {
	profiles, err := q.HouseholdProfileIDs(ctx, household)
	if err != nil {
		return err
	}
	for _, id := range profiles {
		if err := mark(ctx, q, id, "movies.collected_at", "episodes.collected_at"); err != nil {
			return err
		}
	}
	return nil
}
