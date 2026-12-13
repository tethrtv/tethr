package traktcompat

import (
	"errors"
	"net/http"
	"strings"

	"github.com/tethrtv/tethr/internal/core"
)

func metadataJSON(c core.Copy) map[string]any {
	out := map[string]any{"media_type": c.Media, "3d": c.Is3D}
	for key, v := range map[string]*string{"resolution": c.Resolution, "hdr": c.HDR, "audio": c.Audio, "audio_channels": c.Channels} {
		if v != nil {
			out[key] = *v
		}
	}
	return out
}

func (s *Server) collection(w http.ResponseWriter, r *http.Request) {
	kind := singular(r.PathValue("type"))
	if kind != "movie" && kind != "show" {
		writeError(w, http.StatusNotFound, "not_found", "Collection types are movies and shows.")
		return
	}
	viewer := caller(r).ProfileID
	if id := r.PathValue("id"); id != "" && id != "me" {
		p, err := core.Profile(r.Context(), s.DB, viewer)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if !strings.EqualFold(id, p.Username) {
			writeError(w, http.StatusNotFound, "not_found", "You can only read your own collection. Use me or your own username.")
			return
		}
	}
	titles, err := core.Collection(r.Context(), s.DB, viewer, kind)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	total := int64(len(titles))
	if r.URL.Query().Has("page") || r.URL.Query().Has("limit") {
		page := paging(r, 100)
		start := min((page.Page-1)*page.Limit, len(titles))
		titles = titles[start:min(start+page.Limit, len(titles))]
		writePage(w, page.Page, page.Limit, total)
	}
	metadata := strings.Contains(r.URL.Query().Get("extended"), "metadata")
	out := make([]map[string]any, 0, len(titles))
	for _, t := range titles {
		if kind == "movie" {
			item := itemFields(t.Item, map[string]any{"type": "movie", "collected_at": stamp(t.At), "updated_at": stamp(t.Updated)})
			if metadata {
				item["metadata"] = metadataJSON(t.Copy)
			}
			out = append(out, item)
			continue
		}
		var seasons []map[string]any
		for _, e := range t.Episodes {
			if len(seasons) == 0 || seasons[len(seasons)-1]["number"] != e.Season {
				seasons = append(seasons, map[string]any{"number": e.Season, "episodes": []map[string]any{}})
			}
			episode := map[string]any{"number": e.Number, "collected_at": stamp(e.Copy.AddedAt)}
			if metadata {
				episode["metadata"] = metadataJSON(e.Copy)
			}
			last := seasons[len(seasons)-1]
			last["episodes"] = append(last["episodes"].([]map[string]any), episode)
		}
		out = append(out, itemFields(t.Item, map[string]any{
			"type":              "show",
			"last_collected_at": stamp(t.At),
			"last_updated_at":   stamp(t.Updated),
			"seasons":           seasons,
		}))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) collect(w http.ResponseWriter, r *http.Request) {
	var in syncIn
	if !readJSON(w, r, &in) {
		return
	}
	var items []core.Collected
	for _, e := range in.entries(caller(r).ProfileID) {
		c := e.copy
		items = append(items, core.Collected{
			Ref: e.ref,
			Copy: core.CopyChanges{
				Media: c.MediaType, Resolution: c.Resolution, HDR: c.HDR, Audio: c.Audio, Channels: c.AudioChannels, Is3D: c.ThreeD,
			},
			At: parseTime(c.CollectedAt),
		})
	}
	result, err := core.Collect(r.Context(), s.DB, caller(r).ProfileID, items)
	if errors.Is(err, core.ErrShelvesKids) {
		writeError(w, http.StatusForbidden, "read_only", "Kids and guest profiles can see the collection but not change it.")
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"added":     countsJSON(result.Added),
		"updated":   countsJSON(result.Updated),
		"existing":  countsJSON(result.Existing),
		"not_found": notFound(result.NotFound, nil),
	})
}

func (s *Server) uncollect(w http.ResponseWriter, r *http.Request) {
	var in syncIn
	if !readJSON(w, r, &in) {
		return
	}
	var refs []core.Ref
	for _, e := range in.entries(caller(r).ProfileID) {
		refs = append(refs, e.ref)
	}
	result, err := core.Uncollect(r.Context(), s.DB, caller(r).ProfileID, refs)
	if errors.Is(err, core.ErrShelvesKids) {
		writeError(w, http.StatusForbidden, "read_only", "Kids and guest profiles can see the collection but not change it.")
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted":   countsJSON(result.Deleted),
		"not_found": notFound(result.NotFound, nil),
	})
}
