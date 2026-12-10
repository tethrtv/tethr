package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/tethrtv/tethr/internal/dbtest"
)

func TestProfileSharingEndpoints(t *testing.T) {
	mail := &fakeMail{}
	s := &Server{
		DB:             dbtest.New(t),
		Mail:           mail,
		AppURL:         "https://staging.tethr.tv",
		AllowedOrigins: []string{"https://staging.tethr.tv"},
		Cookie:         CookieConfig{Name: "tethr_session"},
	}
	h := s.Handler()
	nathan := signIn(t, h, mail)
	if rec := do(t, h, "POST", "/v1/accounts", `{"email":"sam@example.com","name":"Sam","username":"sam"}`); rec.Code != http.StatusAccepted {
		t.Fatalf("sam signs up = %d %s", rec.Code, rec.Body)
	}
	body := mail.last(t).body
	token := body[strings.Index(body, "token=")+len("token="):]
	sam := do(t, h, "POST", "/v1/auth/verify", `{"token":"`+token[:strings.IndexAny(token, "\n ")]+`"}`).Result().Cookies()[0]

	if rec := do(t, h, "POST", "/v1/history", `{"items":[{"item":{"type":"movie","ids":{"tmdb":27205}},"watched_at":"2026-03-02T21:30:00Z"}]}`, nathan); rec.Code != http.StatusOK {
		t.Fatalf("add history = %d %s", rec.Code, rec.Body)
	}

	rec := do(t, h, "GET", "/v1/me", "", nathan)
	var me Me
	_ = json.Unmarshal(rec.Body.Bytes(), &me)
	if len(me.Profiles) != 1 || me.Profiles[0].Sharing.Recent != ListPrivacyPrivate || me.Profiles[0].Sharing.Year != ListPrivacyPrivate {
		t.Fatalf("sharing starts private = %s", rec.Body)
	}
	profile := strconv.FormatInt(me.Profiles[0].Id, 10)

	rec = do(t, h, "GET", "/v1/users/nathan", "", sam)
	var user User
	_ = json.Unmarshal(rec.Body.Bytes(), &user)
	if rec.Code != http.StatusOK || user.Recent != nil || !user.CanFollow || user.Following {
		t.Fatalf("before sharing = %d %s", rec.Code, rec.Body)
	}

	if rec := do(t, h, "PATCH", "/v1/profiles/"+profile, `{"sharing":{"recent":"public","year":"public"}}`, nathan); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"recent":"public"`) {
		t.Fatalf("share = %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, "PATCH", "/v1/profiles/"+profile, `{"sharing":{"ratings":"friends"}}`, nathan); rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown level = %d %s", rec.Code, rec.Body)
	}
	rec = do(t, h, "GET", "/v1/users/nathan", "", sam)
	user = User{}
	_ = json.Unmarshal(rec.Body.Bytes(), &user)
	if user.Recent == nil || len(*user.Recent) != 1 || (*user.Recent)[0].Day.String() != "2026-03-02" || user.Years == nil || user.Ratings != nil {
		t.Errorf("after sharing = %s", rec.Body)
	}
	if strings.Contains(rec.Body.String(), "21:30") {
		t.Errorf("the time of a play leaks = %s", rec.Body)
	}
	if rec := do(t, h, "GET", "/v1/users/nathan/years/2026", "", sam); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"plays":1`) {
		t.Errorf("their year = %d %s", rec.Code, rec.Body)
	}

	if rec := do(t, h, "PUT", "/v1/users/nathan/follow", "", sam); rec.Code != http.StatusNoContent {
		t.Fatalf("follow = %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, "PUT", "/v1/users/sam/follow", "", sam); rec.Code != http.StatusConflict {
		t.Errorf("following yourself = %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, "GET", "/v1/following", "", sam); !strings.Contains(rec.Body.String(), `"username":"nathan"`) {
		t.Errorf("following = %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, "GET", "/v1/followers", "", nathan); !strings.Contains(rec.Body.String(), `"username":"sam"`) {
		t.Errorf("followers = %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, "GET", "/v1/following/activity", "", sam); rec.Code != http.StatusOK || rec.Body.String() != "[]\n" {
		t.Errorf("activity older than two weeks = %d %s", rec.Code, rec.Body)
	}

	rec = do(t, h, "GET", "/v1/titles/tmdb-27205?type=movie", "", nathan)
	var title TitleDetail
	_ = json.Unmarshal(rec.Body.Bytes(), &title)
	id := strconv.FormatInt(*title.Title.Ids.Tethr, 10)
	if rec := do(t, h, "PUT", "/v1/profile/hidden/"+id, "", nathan); rec.Code != http.StatusNoContent {
		t.Fatalf("keep off = %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, "GET", "/v1/titles/"+id, "", nathan); !strings.Contains(rec.Body.String(), `"off_profile":true`) {
		t.Errorf("title page = %s", rec.Body)
	}
	if rec := do(t, h, "GET", "/v1/profile/hidden", "", nathan); !strings.Contains(rec.Body.String(), `"kept_at"`) {
		t.Errorf("kept off = %s", rec.Body)
	}
	if rec := do(t, h, "GET", "/v1/users/nathan", "", sam); !strings.Contains(rec.Body.String(), `"recent":[]`) {
		t.Errorf("a kept-off film still shows = %s", rec.Body)
	}
	if rec := do(t, h, "PUT", "/v1/profile/hidden/999999999", "", nathan); rec.Code != http.StatusNotFound {
		t.Errorf("keeping off nothing = %d", rec.Code)
	}
	if rec := do(t, h, "DELETE", "/v1/profile/hidden/"+id, "", nathan); rec.Code != http.StatusNoContent {
		t.Errorf("put back = %d %s", rec.Code, rec.Body)
	}

	if rec := do(t, h, "DELETE", "/v1/followers/sam", "", nathan); rec.Code != http.StatusNoContent {
		t.Errorf("remove follower = %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, "GET", "/v1/following", "", sam); rec.Body.String() != "[]\n" {
		t.Errorf("after removal = %s", rec.Body)
	}
}
