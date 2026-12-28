package traktcompat

import (
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/tethrtv/tethr/internal/core"
	"github.com/tethrtv/tethr/internal/store"
)

var imdbID = regexp.MustCompile(`^tt\d+$`)

func titleRef(kind, id string) core.Ref {
	ref := core.Ref{Kind: kind}
	n, err := strconv.ParseInt(id, 10, 64)
	switch {
	case err == nil:
		ref.IDs.Tethr = tethrID(n, catalogueOffset)
		if ref.IDs.Tethr == 0 {
			ref.IDs.Trakt = n
		}
	case imdbID.MatchString(id):
		ref.IDs.IMDB = id
	default:
		ref.IDs.Slug = id
	}
	return ref
}

func userJSON(p store.Profile) map[string]any {
	return map[string]any{
		"username":  p.Username,
		"private":   p.Private,
		"name":      p.Name,
		"vip":       false,
		"vip_ep":    false,
		"director":  false,
		"vip_og":    false,
		"vip_years": 0,
		"ids":       map[string]any{"trakt": p.ID, "slug": strings.ToLower(p.Username), "uuid": p.Uuid.String()},
		"deleted":   false,
		"joined_at": stamp(p.CreatedAt),
		"location":  nil,
		"about":     nil,
		"gender":    nil,
		"age":       nil,
		"images":    map[string]any{"avatar": map[string]string{"full": ""}},
	}
}

func (s *Server) own(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if id := r.PathValue("id"); id != "me" {
			p, err := core.Profile(r.Context(), s.DB, caller(r).ProfileID)
			if err != nil {
				s.fail(w, r, err)
				return
			}
			if !strings.EqualFold(id, p.Username) {
				writeError(w, http.StatusNotFound, "not_found", "You can only read your own data here. Use \"me\" or your own username.")
				return
			}
		}
		next(w, r)
	}
}

func (s *Server) profile(w http.ResponseWriter, r *http.Request) {
	p, err := core.Profile(r.Context(), s.DB, caller(r).ProfileID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, userJSON(p))
}

func (s *Server) titleDetails(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		item, err := core.Describe(r.Context(), s.DB, 0, titleRef(kind, r.PathValue("id")))
		if errors.Is(err, core.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "There's no "+kind+" with that ID.")
			return
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
		runtime := item.Title.RuntimeMinutes
		if kind != "movie" || runtime == nil || !strings.Contains(r.URL.Query().Get("extended"), "full") {
			writeJSON(w, http.StatusOK, titleJSON(item))
			return
		}
		writeJSON(w, http.StatusOK, struct {
			title
			Runtime int16 `json:"runtime"`
		}{titleJSON(item), *runtime})
	}
}

func (s *Server) wantEpisodes(r *http.Request, show core.Ref) error {
	if caller(r).ProfileID == 0 {
		return nil
	}
	err := core.RequestOutline(r.Context(), s.DB, show)
	if errors.Is(err, core.ErrNotFound) {
		return nil
	}
	return err
}

func (s *Server) seasons(w http.ResponseWriter, r *http.Request) {
	show := titleRef("show", r.PathValue("id"))
	if err := s.wantEpisodes(r, show); err != nil {
		s.fail(w, r, err)
		return
	}
	aired, err := core.Aired(r.Context(), s.DB, caller(r).ProfileID, show)
	if errors.Is(err, core.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "There's no show with that ID.")
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	type seasonEpisodes struct {
		season
		Episodes []episode `json:"episodes,omitempty"`
	}
	withEpisodes := strings.Contains(r.URL.Query().Get("extended"), "episodes")
	out := []seasonEpisodes{}
	for _, e := range aired.Episodes {
		if len(out) == 0 || out[len(out)-1].Number != e.Season {
			out = append(out, seasonEpisodes{season: season{Number: e.Season, IDs: ids{Trakt: traktID(aired.Seasons[e.Season], catalogueOffset)}}})
		}
		if withEpisodes {
			last := &out[len(out)-1]
			last.Episodes = append(last.Episodes, episodeJSON(core.Item{Title: aired.Show.Title, Episode: &e}))
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) episodeDetails(w http.ResponseWriter, r *http.Request) {
	seasonNumber, err := strconv.ParseInt(r.PathValue("season"), 10, 32)
	number, numberErr := strconv.ParseInt(r.PathValue("episode"), 10, 32)
	if err != nil || numberErr != nil {
		writeError(w, http.StatusNotFound, "not_found", "Season and episode must be numbers.")
		return
	}
	sn, en, profile := int32(seasonNumber), int32(number), caller(r).ProfileID
	show := titleRef("show", r.PathValue("id"))
	if err := s.wantEpisodes(r, show); err != nil {
		s.fail(w, r, err)
		return
	}
	item, err := core.Describe(r.Context(), s.DB, profile, core.Ref{Kind: "episode", Show: show.IDs, Season: &sn, Number: &en, OrderedFor: profile})
	if errors.Is(err, core.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "There's no episode with that season and number.")
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, episodeJSON(item))
}

func years(v string) core.Years {
	first, last, ranged := strings.Cut(v, "-")
	from, err := strconv.ParseInt(first, 10, 16)
	if err != nil || from < 1 {
		return core.Years{}
	}
	if !ranged {
		return core.Years{From: int(from), To: int(from)}
	}
	to, err := strconv.ParseInt(last, 10, 16)
	if err != nil || to < from {
		return core.Years{}
	}
	return core.Years{From: int(from), To: int(to)}
}

func (s *Server) searchByName(w http.ResponseWriter, r *http.Request) {
	var kinds []string
	for _, t := range strings.Split(r.PathValue("type"), ",") {
		if (t == "movie" || t == "show") && !slices.Contains(kinds, t) {
			kinds = append(kinds, t)
		}
	}
	page := paging(r, 10)
	items := []core.Item{}
	if len(kinds) > 0 {
		kind := ""
		if len(kinds) == 1 {
			kind = kinds[0]
		}
		var err error
		q := r.URL.Query()
		if items, err = core.Search(r.Context(), s.DB, caller(r).ProfileID, q.Get("query"), kind, "catalogue", years(q.Get("years"))); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	start := min((page.Page-1)*page.Limit, len(items))
	out := make([]map[string]any, 0, page.Limit)
	for n, i := range items[start:min(start+page.Limit, len(items))] {
		out = append(out, itemFields(i, map[string]any{"type": i.Kind(), "score": 1000 - start - n}))
	}
	writePage(w, page.Page, page.Limit, int64(len(items)))
	writeJSON(w, http.StatusOK, out)
}
