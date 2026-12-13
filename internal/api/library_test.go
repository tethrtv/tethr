package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

	"github.com/tethrtv/tethr/internal/dbtest"
)

func TestLibraryEndpoints(t *testing.T) {
	mail := &fakeMail{}
	s := &Server{DB: dbtest.New(t), Mail: mail, AppURL: "https://staging.tethr.tv", AllowedOrigins: []string{"https://staging.tethr.tv"}, Cookie: CookieConfig{Name: "tethr_session"}}
	h := s.Handler()
	cookie := signIn(t, h, mail)

	rec := do(t, h, "POST", "/v1/library", `{"items":[
		{"item":{"type":"movie","ids":{"tmdb":27205}},"media_type":"bluray","resolution":"uhd_4k","hdr":"dolby_vision","audio":"dolby_atmos","audio_channels":"7.1.4"},
		{"item":{"type":"movie","ids":{"tmdb":603}},"media_type":"vhs"},
		{"item":{"type":"season","show":{"tmdb":1396},"season":1},"media_type":"dvd"}]}`, cookie)
	var added SyncResult
	_ = json.Unmarshal(rec.Body.Bytes(), &added)
	if rec.Code != http.StatusOK || added.Added != 3 {
		t.Fatalf("add = %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, "POST", "/v1/library", `{"items":[{"item":{"type":"movie","ids":{"tmdb":27205}},"media_type":"floppy"}]}`, cookie); rec.Code != http.StatusBadRequest {
		t.Errorf("a made-up format = %d %s", rec.Code, rec.Body)
	}

	var page LibraryPage
	_ = json.Unmarshal(do(t, h, "GET", "/v1/library?sort=title", "", cookie).Body.Bytes(), &page)
	if page.Total != 3 || page.Uhd != 1 || page.Tape != 1 || page.Page != 1 || page.Limit != 50 || len(page.Items) != 3 {
		t.Fatalf("library = %+v", page)
	}
	var inception, matrix *LibraryEntry
	for i, e := range page.Items {
		switch *e.Item.Title.Ids.Tmdb {
		case 27205:
			inception = &page.Items[i]
		case 603:
			matrix = &page.Items[i]
		}
	}
	if inception == nil || matrix == nil {
		t.Fatalf("library = %+v", page.Items)
	}
	c := inception.Copies[0]
	if c.MediaType != "bluray" || c.Resolution == nil || *c.Resolution != "uhd_4k" || *c.Hdr != "dolby_vision" || *c.AudioChannels != "7.1.4" || c.Source != "hand" {
		t.Errorf("4K copy = %+v", c)
	}
	if inception.Seasons != nil || inception.Rating != nil || inception.Paused != nil {
		t.Errorf("a film = %+v", inception)
	}

	var only LibraryPage
	_ = json.Unmarshal(do(t, h, "GET", "/v1/library?format=uhd", "", cookie).Body.Bytes(), &only)
	if only.Total != 1 || *only.Items[0].Item.Title.Ids.Tmdb != 27205 {
		t.Errorf("4K only = %+v", only)
	}
	if rec := do(t, h, "GET", "/v1/library?letter=zz", "", cookie); rec.Code != http.StatusBadRequest {
		t.Errorf("a two-letter letter = %d", rec.Code)
	}

	tape := strconv.FormatInt(matrix.Copies[0].Id, 10)
	if rec := do(t, h, "PUT", "/v1/library/copies/"+tape+"/lent", `{"to":"Sam"}`, cookie); rec.Code != http.StatusNoContent {
		t.Errorf("lend = %d %s", rec.Code, rec.Body)
	}
	var lent LibraryPage
	_ = json.Unmarshal(do(t, h, "GET", "/v1/library?shelf=lent", "", cookie).Body.Bytes(), &lent)
	if lent.Total != 1 || *lent.Items[0].Copies[0].LentTo != "Sam" {
		t.Errorf("lent = %+v", lent)
	}
	if rec := do(t, h, "DELETE", "/v1/library/copies/"+tape+"/lent", "", cookie); rec.Code != http.StatusNoContent {
		t.Errorf("given back = %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, "PUT", "/v1/library/copies/"+tape, `{"media_type":"dvd"}`, cookie); rec.Code != http.StatusNoContent {
		t.Errorf("change = %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, "PUT", "/v1/library/copies/999999", `{"media_type":"dvd"}`, cookie); rec.Code != http.StatusNotFound {
		t.Errorf("change a copy that isn't there = %d", rec.Code)
	}

	var shelves []LibraryShelf
	_ = json.Unmarshal(do(t, h, "GET", "/v1/library/shelves?size=2", "", cookie).Body.Bytes(), &shelves)
	if len(shelves) < 2 || shelves[0].Shelf != "new" || shelves[0].Page.Total != 3 || len(shelves[0].Page.Items) != 2 {
		t.Errorf("shelves = %+v", shelves)
	}
	if rec := do(t, h, "GET", "/v1/library/pick", "", cookie); rec.Code != http.StatusOK {
		t.Errorf("pick = %d %s", rec.Code, rec.Body)
	}

	var detail LibraryDetail
	rec = do(t, h, "GET", "/v1/library/titles/"+strconv.FormatInt(*inception.Item.Title.Ids.Tethr, 10), "", cookie)
	_ = json.Unmarshal(rec.Body.Bytes(), &detail)
	if rec.Code != http.StatusOK || len(detail.Household) != 1 || !detail.Household[0].You || detail.Show != nil {
		t.Errorf("detail = %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, "GET", "/v1/library/titles/999999", "", cookie); rec.Code != http.StatusNotFound {
		t.Errorf("detail of nothing = %d", rec.Code)
	}
	var twice LibraryPage
	_ = json.Unmarshal(do(t, h, "GET", "/v1/library?shelf=nobody", "", cookie).Body.Bytes(), &twice)
	if twice.Total != 3 || twice.Watched != 0 {
		t.Errorf("nobody = %+v", twice)
	}
	if rec := do(t, h, "POST", "/v1/history", `{"items":[{"item":{"type":"movie","ids":{"tmdb":27205}}}]}`, cookie); rec.Code != http.StatusOK {
		t.Fatalf("watch = %d %s", rec.Code, rec.Body)
	}
	var after LibraryPage
	_ = json.Unmarshal(do(t, h, "GET", "/v1/library", "", cookie).Body.Bytes(), &after)
	if after.Watched != 1 {
		t.Errorf("watched after a play = %d", after.Watched)
	}
	if rec := do(t, h, "DELETE", "/v1/library/copies/"+tape, "", cookie); rec.Code != http.StatusNoContent {
		t.Errorf("remove = %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, "DELETE", "/v1/library/copies/"+tape, "", cookie); rec.Code != http.StatusNotFound {
		t.Errorf("remove twice = %d", rec.Code)
	}
}
