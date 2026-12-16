package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/tethrtv/tethr/internal/core"
	"github.com/tethrtv/tethr/internal/dbtest"
)

func TestCalendarLink(t *testing.T) {
	mail := &fakeMail{}
	s := &Server{DB: dbtest.New(t), Mail: mail, AppURL: "https://staging.tethr.tv", APIURL: "https://api.staging.tethr.tv", AllowedOrigins: []string{"https://staging.tethr.tv"}, Cookie: CookieConfig{Name: "tethr_session"}}
	h := s.Handler()
	cookie := signIn(t, h, mail)
	ctx := context.Background()

	var me Me
	_ = json.Unmarshal(do(t, h, "GET", "/v1/me", "", cookie).Body.Bytes(), &me)
	app, err := core.CreateApp(ctx, s.DB, "A player", nil)
	if err != nil {
		t.Fatal(err)
	}
	device, err := core.StartDeviceCode(ctx, s.DB, app.ClientID)
	if err != nil {
		t.Fatal(err)
	}
	if rec := do(t, h, "POST", "/v1/devices/"+device.UserCode+"/approve", `{"profile_id":`+strconv.FormatInt(me.Profiles[0].Id, 10)+`}`, cookie); rec.Code != http.StatusNoContent {
		t.Fatalf("approve = %d %s", rec.Code, rec.Body)
	}
	tokens, err := core.PollDeviceCode(ctx, s.DB, app.ClientID, "", device.Code, "A player")
	if err != nil {
		t.Fatal(err)
	}

	link := func(body []byte) CalendarLink {
		t.Helper()
		var l CalendarLink
		if err := json.Unmarshal(body, &l); err != nil {
			t.Fatalf("%s: %v", body, err)
		}
		return l
	}
	rec := do(t, h, "GET", "/v1/calendar", "", cookie)
	site := link(rec.Body.Bytes())
	if !strings.HasPrefix(site.Url, "https://api.staging.tethr.tv/calendar/") || !strings.HasSuffix(site.Url, ".ics") || site.Webcal != "webcal://"+strings.TrimPrefix(site.Url, "https://") {
		t.Errorf("link = %+v", site)
	}
	rec = bearer(t, h, "GET", "/v1/calendar", "", tokens.Access)
	if fromApp := link(rec.Body.Bytes()); fromApp.Url != site.Url {
		t.Errorf("an app got %q, want the same link as the website %q", fromApp.Url, site.Url)
	}
	if rec := bearer(t, h, "POST", "/v1/calendar/reset", "", tokens.Access); rec.Code != http.StatusForbidden {
		t.Errorf("an app reset the link: %d %s", rec.Code, rec.Body)
	}
	rec = do(t, h, "POST", "/v1/calendar/reset", "", cookie)
	if reset := link(rec.Body.Bytes()); rec.Code != http.StatusOK || reset.Url == site.Url {
		t.Errorf("reset = %d %+v", rec.Code, reset)
	}
}
