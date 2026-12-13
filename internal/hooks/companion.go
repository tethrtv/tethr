package hooks

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/tethrtv/tethr/internal/core"
)

const maxChunk = 1000

type ids struct {
	TMDB int64  `json:"tmdb"`
	IMDB string `json:"imdb"`
	TVDB int64  `json:"tvdb"`
}

func (i ids) core() core.IDs { return core.IDs{TMDB: i.TMDB, IMDB: i.IMDB, TVDB: i.TVDB} }

type item struct {
	Type   string `json:"type"`
	IDs    ids    `json:"ids"`
	Show   ids    `json:"show"`
	Season *int32 `json:"season"`
	Number *int32 `json:"number"`
}

func (i item) ref() core.Ref {
	switch i.Type {
	case "movie":
		return core.Ref{Kind: "movie", IDs: i.IDs.core()}
	case "episode":
		if i.Season != nil && i.Number != nil && i.Show.core() != (core.IDs{}) {
			return core.Ref{Kind: "episode", Show: i.Show.core(), Season: i.Season, Number: i.Number}
		}
		return core.Ref{Kind: "episode", IDs: i.IDs.core()}
	}
	return core.Ref{}
}

type companionPlay struct {
	Server string `json:"server"`
	User   struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"user"`
	Event    string   `json:"event"`
	Item     item     `json:"item"`
	Progress float64  `json:"progress"`
	Duration *float64 `json:"duration"`
}

func companion(r *http.Request) (event, error) {
	var p companionPlay
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		return event{}, errors.New("send the play as JSON")
	}
	if p.Item.Type != "movie" && p.Item.Type != "episode" {
		return event{}, errors.New("the item type must be movie or episode")
	}
	e := event{
		server: p.Server, userID: p.User.ID, userName: p.User.Name, ref: p.Item.ref(),
		progress: p.Progress, duration: p.Duration, imdb: p.Item.IDs.IMDB,
	}
	if p.Item.IDs.TVDB > 0 {
		e.tvdb = strconv.FormatInt(p.Item.IDs.TVDB, 10)
	}
	switch p.Event {
	case "start":
		e.action = started
	case "pause":
		e.action = paused
	case "stop":
		e.action = paused
		if p.Progress >= 80 {
			e.action = finished
		}
	case "watched":
		e.action = marked
	default:
		return event{}, errors.New("the event must be start, pause, stop or watched")
	}
	return e, nil
}

type libraryChunk struct {
	Sync  string `json:"sync"`
	Start bool   `json:"start"`
	Done  bool   `json:"done"`
	Total *int   `json:"total"`
	Items []struct {
		item
		Quality struct {
			Resolution string `json:"resolution"`
			HDR        string `json:"hdr"`
			Audio      string `json:"audio"`
			Channels   string `json:"audio_channels"`
			ThreeD     bool   `json:"3d"`
		} `json:"quality"`
	} `json:"items"`
}

func (s *Server) library(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		secret := r.PathValue("secret")
		if !s.allow(w, secret) {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		var in libraryChunk
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, "send the library as JSON", http.StatusBadRequest)
			return
		}
		if in.Sync == "" || len(in.Sync) > 64 || len(in.Items) > maxChunk {
			http.Error(w, "each chunk needs a sync of up to 64 characters and up to 1,000 items", http.StatusBadRequest)
			return
		}
		if in.Done && in.Total == nil {
			http.Error(w, "the last chunk needs the total number of items sent", http.StatusBadRequest)
			return
		}
		chunk := core.ServerLibrary{Kind: kind, Secret: secret, Sync: in.Sync, Start: in.Start, Done: in.Done}
		if in.Total != nil {
			chunk.Total = *in.Total
		}
		for _, i := range in.Items {
			q := i.Quality
			chunk.Items = append(chunk.Items, core.ServerCopy{Ref: i.ref(), Copy: core.CopyChanges{
				Resolution: q.Resolution, HDR: q.HDR, Audio: q.Audio, Channels: q.Channels, Is3D: q.ThreeD,
			}})
		}
		result, err := core.SyncServerLibrary(r.Context(), s.DB, chunk)
		if errors.Is(err, core.ErrNotFound) {
			http.Error(w, "there's no media server with this address", http.StatusNotFound)
			return
		}
		if errors.Is(err, core.ErrSnapshotShort) {
			s.Log.Warn("media server library didn't match its total, nothing was removed", "kind", kind, "server", result.Server, "sync", chunk.Sync, "total", chunk.Total)
			http.Error(w, "the items received don't match the total, so nothing was removed. Start a new sync", http.StatusConflict)
			return
		}
		if errors.Is(err, core.ErrSnapshotEmpty) {
			s.Log.Warn("media server sent an empty library, nothing was removed", "kind", kind, "server", result.Server, "sync", chunk.Sync)
			http.Error(w, "the library sent is empty, so nothing was removed. Check the server can see its media folders", http.StatusConflict)
			return
		}
		if err != nil {
			s.Log.Error("media server library failed", "kind", kind, "server", result.Server, "sync", chunk.Sync, "err", err)
			http.Error(w, "something went wrong", http.StatusInternalServerError)
			return
		}
		if result.Stale {
			http.Error(w, "this sync was replaced or never started. Start a new sync", http.StatusConflict)
			return
		}
		if result.Finished {
			s.Log.Info("media server library synced", "kind", kind, "server", result.Server, "added", result.Added, "kept", result.Kept, "removed", result.Removed, "not_found", result.NotFound)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"added": result.Added, "kept": result.Kept, "not_found": result.NotFound,
			"removed": result.Removed, "stale": result.Stale, "finished": result.Finished,
		})
	}
}
