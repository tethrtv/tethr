package hooks

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tethrtv/tethr/internal/core"
)

func TestCompanionLibrary(t *testing.T) {
	h := newHousehold(t)
	_, secret, err := core.AddMediaServer(context.Background(), h.db, h.account, "plex")
	if err != nil {
		t.Fatal(err)
	}
	send := func(path, body string) (int, map[string]any) {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		rec := httptest.NewRecorder()
		h.mux.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	path := "/hooks/plex/" + secret + "/library"

	code, out := send(path, `{"sync":"s1","start":true,"items":[
		{"type":"movie","ids":{"tmdb":27205},"quality":{"resolution":"uhd_4k","hdr":"hdr10","audio":"dolby_truehd","audio_channels":"7.1"}},
		{"type":"movie","ids":{"imdb":"tt0133093"}},
		{"type":"episode","show":{"tmdb":1396},"season":1,"number":1},
		{"type":"movie"}]}`)
	if code != http.StatusOK || out["added"] != 3.0 || out["not_found"] != 1.0 {
		t.Fatalf("first chunk = %d %v", code, out)
	}
	if code, out := send(path, `{"sync":"s1","done":true,"total":4,"items":[]}`); code != http.StatusOK || out["finished"] != true {
		t.Errorf("last chunk = %d %v", code, out)
	}
	if code, out := send(path, `{"sync":"s2","start":true,"done":true,"total":1,"items":[{"type":"movie","ids":{"tmdb":27205}}]}`); code != http.StatusOK || out["removed"] != 2.0 {
		t.Errorf("next snapshot = %d %v", code, out)
	}

	if code, _ := send("/hooks/plex/nope/library", `{"sync":"s1","items":[]}`); code != http.StatusNotFound {
		t.Errorf("unknown server = %d", code)
	}
	if code, _ := send(path, `{"sync":"s1","done":true,"total":0,"items":[]}`); code != http.StatusConflict {
		t.Errorf("an old sync = %d", code)
	}
	send(path, `{"sync":"s4","start":true,"items":[{"type":"movie","ids":{"tmdb":603}}]}`)
	if code, _ := send(path, `{"sync":"s4","done":true,"total":9,"items":[]}`); code != http.StatusConflict {
		t.Errorf("a sync missing a chunk = %d", code)
	}
	if code, _ := send(path, `{"sync":"s4","done":true,"items":[]}`); code != http.StatusBadRequest {
		t.Errorf("no total = %d", code)
	}
	if code, _ := send(path, `{"items":[]}`); code != http.StatusBadRequest {
		t.Errorf("no sync = %d", code)
	}
	if code, _ := send(path, `not json`); code != http.StatusBadRequest {
		t.Errorf("bad body = %d", code)
	}
	if code, _ := send(path, `{"sync":"s3","items":[`+strings.Repeat(`{"type":"movie"},`, maxChunk)+`{"type":"movie"}]}`); code != http.StatusBadRequest {
		t.Errorf("too many items = %d", code)
	}
}

func TestCompanionPlays(t *testing.T) {
	h := newHousehold(t)
	_, secret, err := core.AddMediaServer(context.Background(), h.db, h.account, "jellyfin")
	if err != nil {
		t.Fatal(err)
	}
	path := "/hooks/jellyfin/" + secret + "/play"
	const film = `{"server":"Home","user":{"id":"u1","name":"Sam"},"item":{"type":"movie","ids":{"tmdb":603}},"duration":8160,`

	if code := h.post(path, "application/json", film+`"event":"stop","progress":95}`); code != http.StatusNoContent {
		t.Fatalf("unmatched play = %d", code)
	}
	h.matchEveryone(t)
	if got := h.history(t); len(got) != 1 {
		t.Fatalf("the held play should land once matched, history = %v", got)
	}
	if code := h.post(path, "application/json", film+`"event":"start","progress":2}`); code != http.StatusNoContent {
		t.Errorf("start = %d", code)
	}
	h.post(path, "application/json", film+`"event":"stop","progress":40}`)
	if got := h.history(t); len(got) != 1 {
		t.Errorf("stopping early shouldn't count as a play, history = %v", got)
	}
	if code := h.post(path, "application/json", film+`"event":"stopped","progress":95}`); code != http.StatusBadRequest {
		t.Errorf("an unknown event = %d", code)
	}
	if code := h.post(path, "application/json", `{"user":{"id":"u1"},"event":"stop","item":{"type":"show"}}`); code != http.StatusBadRequest {
		t.Errorf("an unknown item type = %d", code)
	}
	const pilot = `{"user":{"id":"u1","name":"Sam"},"event":"stop","progress":97,"item":{"type":"episode","show":{"tmdb":1396},"season":1,"number":1}}`
	h.post(path, "application/json", pilot)
	if got := h.history(t); len(got) != 2 {
		t.Errorf("an episode by show, season and number, history = %v", got)
	}
}
