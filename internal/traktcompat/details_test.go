package traktcompat

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tethrtv/tethr/internal/core"
	"github.com/tethrtv/tethr/internal/dbtest"
)

func catalogueTitle(t *testing.T, db *pgxpool.Pool, kind string, w core.WikidataTitle) {
	t.Helper()
	if _, err := core.SeedTitle(context.Background(), db, kind, w, 0, false); err != nil {
		t.Fatal(err)
	}
}

func heatAndSeverance(t *testing.T, db *pgxpool.Pool) {
	t.Helper()
	catalogueTitle(t, db, "movie", core.WikidataTitle{QID: "Q1", Name: "Heat", Year: 1995, Runtime: 170, TMDB: 949, IDs: map[string][]string{"imdb": {"tt0113277"}}, Sitelinks: 90})
	catalogueTitle(t, db, "movie", core.WikidataTitle{QID: "Q2", Name: "Heat", Year: 1986, TMDB: 13667, Sitelinks: 20})
	catalogueTitle(t, db, "show", core.WikidataTitle{QID: "Q3", Name: "Severance", Year: 2022, TMDB: 95396, IDs: map[string][]string{"imdb": {"tt11280740"}, "tvdb": {"371980"}}, Sitelinks: 60})
	shows, err := core.LookUp(context.Background(), db, "show", core.IDs{TMDB: 95396}, false)
	if err != nil || len(shows) != 1 {
		t.Fatal(shows, err)
	}
	past, future := time.Now().AddDate(-1, 0, 0), time.Now().AddDate(0, 1, 0)
	if err := core.SaveOutline(context.Background(), db, shows[0].Title.ID, []core.OutlineEpisode{
		{TMDBID: 11, Season: 1, Number: 1, FirstAired: &past},
		{TMDBID: 12, Season: 1, Number: 2, FirstAired: &past},
		{TMDBID: 21, Season: 2, Number: 1, FirstAired: &past},
		{TMDBID: 22, Season: 2, Number: 2, FirstAired: &future},
	}); err != nil {
		t.Fatal(err)
	}
}

func idsOf(item any) map[string]any {
	return item.(map[string]any)["ids"].(map[string]any)
}

func TestOwnProfileReads(t *testing.T) {
	db := dbtest.New(t)
	c, _ := signIn(t, db)
	heatAndSeverance(t, db)

	me := c.valid("GET", "/users/me", nil, http.StatusOK)
	if me["username"] != "nathan" || me["private"] != true || idsOf(me)["slug"] != "nathan" {
		t.Errorf("me = %v", me)
	}
	if byName := c.valid("GET", "/users/Nathan?extended=full", nil, http.StatusOK); byName["username"] != "nathan" {
		t.Errorf("by username = %v", byName)
	}

	c.valid("POST", "/sync/history", map[string]any{"movies": []any{map[string]any{"ids": map[string]any{"tmdb": 949}}}}, http.StatusCreated)
	c.valid("POST", "/sync/watchlist", map[string]any{"movies": []any{map[string]any{"ids": map[string]any{"tmdb": 13667}}}}, http.StatusCreated)
	c.valid("POST", "/sync/ratings", map[string]any{"movies": []any{map[string]any{"ids": map[string]any{"tmdb": 949}, "rating": 9}}}, http.StatusCreated)

	if watched := c.list("GET", "/users/me/watched/movies", nil); len(watched) != 1 || watched[0]["plays"] != 1.0 {
		t.Errorf("watched = %v", watched)
	}
	if shows := c.list("GET", "/users/nathan/watched/shows", nil); len(shows) != 0 {
		t.Errorf("watched shows = %v", shows)
	}
	for _, path := range []string{"/users/me/watchlist", "/users/me/watchlist/movies", "/users/me/watchlist/movies/added", "/users/me/watchlist/movies/added/desc"} {
		if listed := c.list("GET", path, nil); len(listed) != 1 || idsOf(listed[0]["movie"])["tmdb"] != 13667.0 {
			t.Errorf("%s = %v", path, listed)
		}
	}
	if none := c.list("GET", "/users/me/watchlist/shows", nil); len(none) != 0 {
		t.Errorf("watchlist shows = %v", none)
	}
	for _, path := range []string{"/users/me/ratings", "/users/me/ratings/movies", "/users/me/ratings/movies/9"} {
		if rated := c.list("GET", path, nil); len(rated) != 1 || rated[0]["rating"] != 9.0 {
			t.Errorf("%s = %v", path, rated)
		}
	}
	if none := c.list("GET", "/users/me/ratings/movies/3", nil); len(none) != 0 {
		t.Errorf("ratings of 3 = %v", none)
	}

	for _, path := range []string{"/users/someone", "/users/someone/watched/movies", "/users/someone/watchlist/movies", "/users/someone/ratings/movies"} {
		if rec := c.do("GET", path, nil); rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d", path, rec.Code)
		}
	}
	if rec := c.do("GET", "/users/likes/lists", nil); rec.Code != http.StatusOK || rec.Body.String() != "[]\n" {
		t.Errorf("likes = %d %s", rec.Code, rec.Body)
	}

	c.token = ""
	if rec := c.do("GET", "/users/me", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("signed out = %d", rec.Code)
	}
}

func TestTitleDetails(t *testing.T) {
	db := dbtest.New(t)
	c, _ := signIn(t, db)
	heatAndSeverance(t, db)

	heat := c.valid("GET", "/movies/tt0113277", nil, http.StatusOK)
	if heat["title"] != "Heat" || heat["year"] != 1995.0 || idsOf(heat)["tmdb"] != 949.0 || heat["runtime"] != nil {
		t.Errorf("heat = %v", heat)
	}
	slug, id := idsOf(heat)["slug"].(string), idsOf(heat)["trakt"].(float64)
	for _, path := range []string{"/movies/" + slug + "?extended=full", "/movies/" + strconv.FormatInt(int64(id), 10) + "?extended=full"} {
		if full := c.valid("GET", path, nil, http.StatusOK); full["runtime"] != 170.0 || full["title"] != "Heat" {
			t.Errorf("%s = %v", path, full)
		}
	}
	show := c.valid("GET", "/shows/tt11280740?extended=full", nil, http.StatusOK)
	if show["title"] != "Severance" || idsOf(show)["tvdb"] != 371980.0 {
		t.Errorf("show = %v", show)
	}
	for _, path := range []string{"/movies/nope", "/movies/tt11280740", "/shows/tt0113277", "/shows/nope/seasons", "/shows/tt11280740/seasons/1/episodes/9", "/shows/tt11280740/seasons/x/episodes/1"} {
		if rec := c.do("GET", path, nil); rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d", path, rec.Code)
		}
	}

	seasons := c.list("GET", "/shows/tt11280740/seasons", nil)
	if len(seasons) != 2 || seasons[0]["number"] != 1.0 || seasons[1]["number"] != 2.0 || seasons[0]["episodes"] != nil {
		t.Fatalf("seasons = %v", seasons)
	}
	if idsOf(seasons[0])["trakt"].(float64) <= catalogueOffset {
		t.Errorf("season ids = %v", seasons[0])
	}
	withEpisodes := c.list("GET", "/shows/"+idsOf(show)["slug"].(string)+"/seasons?extended=episodes", nil)
	first, second := withEpisodes[0]["episodes"].([]any), withEpisodes[1]["episodes"].([]any)
	if len(first) != 2 || len(second) != 1 {
		t.Fatalf("episodes = %v", withEpisodes)
	}
	if e := first[1].(map[string]any); e["season"] != 1.0 || e["number"] != 2.0 || idsOf(e)["tmdb"] != 12.0 {
		t.Errorf("episode = %v", e)
	}

	episode := c.valid("GET", "/shows/tt11280740/seasons/1/episodes/2?extended=full", nil, http.StatusOK)
	if episode["season"] != 1.0 || episode["number"] != 2.0 || idsOf(episode)["tmdb"] != 12.0 || episode["runtime"] != nil {
		t.Errorf("episode details = %v", episode)
	}
	if idsOf(episode)["trakt"] != idsOf(first[1])["trakt"] {
		t.Errorf("episode id %v differs from the season listing's %v", idsOf(episode)["trakt"], idsOf(first[1])["trakt"])
	}

	c.token = ""
	if signedOut := c.list("GET", "/shows/tt11280740/seasons", nil); len(signedOut) != 2 {
		t.Errorf("signed out seasons = %v", signedOut)
	}
}

func TestSearchByName(t *testing.T) {
	db := dbtest.New(t)
	c, _ := signIn(t, db)
	heatAndSeverance(t, db)

	films := c.list("GET", "/search/movie?query=heat", nil)
	if len(films) != 2 || films[0]["type"] != "movie" || films[0]["movie"].(map[string]any)["year"] != 1995.0 || films[0]["score"].(float64) <= films[1]["score"].(float64) {
		t.Fatalf("films = %v", films)
	}
	if in1986 := c.list("GET", "/search/movie?query=heat&years=1986", nil); len(in1986) != 1 || idsOf(in1986[0]["movie"])["tmdb"] != 13667.0 {
		t.Errorf("1986 = %v", in1986)
	}
	if nineties := c.list("GET", "/search/movie?query=heat&years=1990-1999", nil); len(nineties) != 1 || idsOf(nineties[0]["movie"])["tmdb"] != 949.0 {
		t.Errorf("nineties = %v", nineties)
	}
	if shows := c.list("GET", "/search/show?query=Severance", nil); len(shows) != 1 || shows[0]["type"] != "show" {
		t.Errorf("shows = %v", shows)
	}
	if both := c.list("GET", "/search/movie,show,episode?query=e", nil); len(both) != 0 {
		t.Errorf("one letter = %v", both)
	}
	if both := c.list("GET", "/search/show,movie?query=severance", nil); len(both) != 1 {
		t.Errorf("both kinds = %v", both)
	}
	for _, path := range []string{"/search/person?query=heat", "/search/movie", "/search/movie?query=+"} {
		if none := c.list("GET", path, nil); len(none) != 0 {
			t.Errorf("%s = %v", path, none)
		}
	}
	rec := c.do("GET", "/search/movie?query=heat&page=2&limit=1", nil)
	if rec.Header().Get("X-Pagination-Item-Count") != "2" || rec.Header().Get("X-Pagination-Page-Count") != "2" {
		t.Errorf("paging = %v", rec.Header())
	}
	for _, path := range []string{"/search/movie?query=heat&page=9223372036854775807", "/users/me/ratings?page=9223372036854775807&limit=1000"} {
		if far := c.list("GET", path, nil); len(far) != 0 {
			t.Errorf("%s = %v", path, far)
		}
	}

	c.token = ""
	if signedOut := c.list("GET", "/search/movie?query=heat", nil); len(signedOut) != 2 {
		t.Errorf("signed out = %v", signedOut)
	}
}

func TestScrobbleByName(t *testing.T) {
	db := dbtest.New(t)
	c, _ := signIn(t, db)
	heatAndSeverance(t, db)

	stopped := c.valid("POST", "/scrobble/stop", map[string]any{"progress": 90.0, "movie": map[string]any{"title": "Heat", "year": 1995}}, http.StatusCreated)
	if stopped["action"] != "scrobble" || idsOf(stopped["movie"])["tmdb"] != 949.0 {
		t.Errorf("by name and year = %v", stopped)
	}
	for _, movie := range []map[string]any{{"title": "Heat"}, {"title": "Heat", "year": 2001}, {"title": "Nothing Like This", "year": 1995}, {"year": 1995}} {
		if rec := c.do("POST", "/scrobble/stop", map[string]any{"progress": 90.0, "movie": movie}); rec.Code != http.StatusNotFound {
			t.Errorf("%v = %d", movie, rec.Code)
		}
	}
	for _, show := range []map[string]any{{"title": "Severance"}, {"title": "Severance", "year": "2022-02-18"}, {"title": "Severance", "year": 2022.5}} {
		body := map[string]any{"progress": 90.0, "show": show, "episode": map[string]any{"season": 1, "number": 1}}
		if rec := c.do("POST", "/scrobble/stop", body); rec.Code != http.StatusNotFound {
			t.Errorf("%v = %d", show, rec.Code)
		}
	}

	episode := map[string]any{"progress": 90.0, "show": map[string]any{"title": "severance", "year": "2022"}, "episode": map[string]any{"season": 1, "number": 2}}
	scrobbled := c.valid("POST", "/scrobble/stop", episode, http.StatusCreated)
	if idsOf(scrobbled["show"])["tmdb"] != 95396.0 || scrobbled["episode"].(map[string]any)["number"] != 2.0 {
		t.Errorf("episode by show name = %v", scrobbled)
	}
	if history := c.list("GET", "/sync/history", nil); len(history) != 2 {
		t.Errorf("history = %v", history)
	}
}

func TestAskingForEpisodesFetchesThem(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	c, _ := signIn(t, db)
	catalogueTitle(t, db, "show", core.WikidataTitle{QID: "Q3", Name: "Severance", Year: 2022, TMDB: 95396, IDs: map[string][]string{"imdb": {"tt11280740"}}, Sitelinks: 60})
	catalogueTitle(t, db, "show", core.WikidataTitle{QID: "Q4", Name: "Andor", Year: 2022, TMDB: 83867, IDs: map[string][]string{"imdb": {"tt9253284"}}, Sitelinks: 60})
	due := func() []int32 {
		t.Helper()
		rows, err := core.DueOutlines(ctx, db, 10)
		if err != nil {
			t.Fatal(err)
		}
		ids := []int32{}
		for _, r := range rows {
			ids = append(ids, *r.TmdbID)
		}
		return ids
	}

	token := c.token
	c.token = ""
	if seasons := c.list("GET", "/shows/tt11280740/seasons", nil); len(seasons) != 0 {
		t.Fatalf("seasons = %v", seasons)
	}
	if rec := c.do("GET", "/shows/tt9253284/seasons/1/episodes/1", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("episode = %d", rec.Code)
	}
	if got := due(); len(got) != 0 {
		t.Fatalf("an app with nobody signed in queued %v", got)
	}

	c.token = token
	if seasons := c.list("GET", "/shows/tt11280740/seasons?extended=episodes", nil); len(seasons) != 0 {
		t.Fatalf("seasons before the fetch = %v", seasons)
	}
	if got := due(); len(got) != 1 || got[0] != 95396 {
		t.Fatalf("due after asking for seasons = %v", got)
	}
	if rec := c.do("GET", "/shows/tt9253284/seasons/1/episodes/1", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("episode before the fetch = %d", rec.Code)
	}
	if got := due(); len(got) != 2 {
		t.Fatalf("due after asking for an episode = %v", got)
	}
	if rec := c.do("GET", "/shows/nope/seasons", nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown show = %d", rec.Code)
	}

	shows, err := core.LookUp(ctx, db, "show", core.IDs{TMDB: 95396}, false)
	if err != nil || len(shows) != 1 {
		t.Fatal(shows, err)
	}
	past := time.Now().AddDate(-1, 0, 0)
	if err := core.SaveOutline(ctx, db, shows[0].Title.ID, []core.OutlineEpisode{{TMDBID: 11, Season: 1, Number: 1, FirstAired: &past}}); err != nil {
		t.Fatal(err)
	}
	seasons := c.list("GET", "/shows/tt11280740/seasons?extended=episodes", nil)
	if len(seasons) != 1 || len(seasons[0]["episodes"].([]any)) != 1 {
		t.Errorf("seasons after the fetch = %v", seasons)
	}
}
