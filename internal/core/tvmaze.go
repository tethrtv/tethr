package core

import (
	"context"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tethrtv/tethr/internal/store"
)

type TVmazeLookup struct {
	TitleID int64
	TVDB    string
	IMDb    string
}

type TVmazeShow struct {
	ID      int32
	Updated int64
}

type TVmazeEpisode struct {
	ID      int32
	Season  int32
	Number  *int32
	Kind    string
	AirDate *time.Time
	AirsAt  *time.Time
	Runtime *int32
}

func DueTVmazeLookups(ctx context.Context, db *pgxpool.Pool, limit int32) ([]TVmazeLookup, error) {
	rows, err := store.New(db).DueTVmazeLookups(ctx, limit)
	if err != nil {
		return nil, err
	}
	out := make([]TVmazeLookup, 0, len(rows))
	for _, r := range rows {
		out = append(out, TVmazeLookup{TitleID: r.ID, TVDB: r.Tvdb, IMDb: r.Imdb})
	}
	return out, nil
}

func SaveTVmazeLookup(ctx context.Context, db *pgxpool.Pool, titleID int64, tvmazeID int32) (bool, error) {
	added := false
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.MarkTVmazeLookup(ctx, titleID); err != nil {
			return err
		}
		if tvmazeID == 0 {
			return nil
		}
		n, err := q.AddTVmazeID(ctx, store.AddTVmazeIDParams{TitleID: titleID, Value: strconv.Itoa(int(tvmazeID))})
		added = n > 0
		return err
	})
	return added, err
}

func DueTVmazeShows(ctx context.Context, db *pgxpool.Pool, updates map[int32]int64, limit int32) ([]TVmazeShow, error) {
	ids := make([]int32, 0, len(updates))
	stamps := make([]int64, 0, len(updates))
	for id, at := range updates {
		ids = append(ids, id)
		stamps = append(stamps, at)
	}
	rows, err := store.New(db).DueTVmazeShows(ctx, store.DueTVmazeShowsParams{Ids: ids, Updated: stamps, MaxShows: limit})
	if err != nil {
		return nil, err
	}
	out := make([]TVmazeShow, 0, len(rows))
	for _, r := range rows {
		out = append(out, TVmazeShow{ID: r.ID, Updated: r.Updated})
	}
	return out, nil
}

func SaveTVmazeEpisodes(ctx context.Context, db *pgxpool.Pool, show TVmazeShow, episodes []TVmazeEpisode) error {
	seen := map[int32]bool{}
	ids := make([]int32, 0, len(episodes))
	rows := make([]store.AddTVmazeEpisodesParams, 0, len(episodes))
	for _, e := range episodes {
		if seen[e.ID] {
			continue
		}
		seen[e.ID] = true
		ids = append(ids, e.ID)
		rows = append(rows, store.AddTVmazeEpisodesParams{
			ID: e.ID, ShowID: show.ID, Season: e.Season, Number: e.Number, Kind: e.Kind,
			Airdate: e.AirDate, AirsAt: e.AirsAt, RuntimeMinutes: e.Runtime,
		})
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.SaveTVmazeShow(ctx, store.SaveTVmazeShowParams{ID: show.ID, Updated: show.Updated}); err != nil {
			return err
		}
		if err := q.ClearTVmazeEpisodes(ctx, store.ClearTVmazeEpisodesParams{ShowID: show.ID, Ids: ids}); err != nil {
			return err
		}
		_, err := q.AddTVmazeEpisodes(ctx, rows)
		return err
	})
}
