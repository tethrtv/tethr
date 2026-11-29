package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/tethrtv/tethr/internal/dbtest"
)

func TestRedirects(t *testing.T) {
	tests := []struct {
		uri  string
		want bool
	}{
		{"https://player.example/callback", true},
		{"zuno://trakt/callback", true},
		{"http://localhost:8080/callback", true},
		{"http://127.0.0.1/cb", true},
		{"http://player.example/callback", false},
		{"https://player.example/cb#frag", false},
		{"javascript:alert(1)", false},
		{"/relative", false},
		{"https://", false},
	}
	for _, tt := range tests {
		if got := validRedirect(tt.uri); got != tt.want {
			t.Errorf("validRedirect(%q) = %v, want %v", tt.uri, got, tt.want)
		}
	}
}

func TestRegisterApps(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	accountID, _ := signedUpAccount(t, db)
	other, _ := signedUpOther(t, db)

	app, row, err := RegisterApp(ctx, db, accountID, "  My Player ", []string{"myplayer://tethr/callback", ""}, DeveloperTermsVersion)
	if err != nil {
		t.Fatal(err)
	}
	if row.Name != "My Player" || len(row.RedirectUris) != 1 || !strings.HasPrefix(app.ClientID, "tz_") {
		t.Errorf("registered = %+v", row)
	}
	if _, _, err := RegisterApp(ctx, db, accountID, "", nil, DeveloperTermsVersion); !errors.Is(err, ErrAppName) {
		t.Errorf("no name: %v", err)
	}
	if _, _, err := RegisterApp(ctx, db, accountID, "Bad", []string{"http://evil.example"}, DeveloperTermsVersion); !errors.Is(err, ErrRedirectURI) {
		t.Errorf("plain http: %v", err)
	}

	device, err := StartDeviceCode(ctx, db, app.ClientID)
	if err != nil {
		t.Fatal(err)
	}
	_, profiles, _ := Me(ctx, db, accountID)
	if err := ApproveDevice(ctx, db, accountID, device.UserCode, profiles[0].ID); err != nil {
		t.Fatal(err)
	}
	tokens, err := PollDeviceCode(ctx, db, app.ClientID, app.ClientSecret, device.Code, "")
	if err != nil {
		t.Fatal(err)
	}
	apps, err := ListApps(ctx, db, accountID)
	if err != nil || len(apps) != 1 || apps[0].Connections != 1 {
		t.Fatalf("apps = %+v, %v", apps, err)
	}

	tvOnly := []string{}
	if _, err := UpdateApp(ctx, db, other, row.ID, AppChanges{RedirectURIs: &tvOnly}); !errors.Is(err, ErrNotFound) {
		t.Errorf("someone else's app: %v", err)
	}
	updated, err := UpdateApp(ctx, db, accountID, row.ID, AppChanges{RedirectURIs: &tvOnly})
	if err != nil || len(updated.RedirectUris) != 0 || updated.Name != "My Player" {
		t.Errorf("update = %+v, %v", updated, err)
	}

	secret, err := NewAppSecret(ctx, db, accountID, row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RefreshTokens(ctx, db, app.ClientID, app.ClientSecret, tokens.Refresh); !errors.Is(err, ErrBadSecret) {
		t.Errorf("old secret: %v", err)
	}
	fresh, err := RefreshTokens(ctx, db, app.ClientID, secret, tokens.Refresh)
	if err != nil {
		t.Fatal(err)
	}

	if err := RevokeApp(ctx, db, accountID, row.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := TokenCaller(ctx, db, fresh.Access); !errors.Is(err, ErrInvalidGrant) {
		t.Errorf("token after the app was revoked: %v", err)
	}
	if _, err := StartDeviceCode(ctx, db, app.ClientID); !errors.Is(err, ErrUnknownApp) {
		t.Errorf("device code for a revoked app: %v", err)
	}

	for i := range 10 {
		if _, _, err := RegisterApp(ctx, db, accountID, fmt.Sprintf("App %d", i), nil, DeveloperTermsVersion); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := RegisterApp(ctx, db, accountID, "One more", nil, DeveloperTermsVersion); !errors.Is(err, ErrTooManyApps) {
		t.Errorf("eleventh app: %v", err)
	}
}

func TestReservedAppNames(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	accountID, _ := signedUpAccount(t, db)

	for _, name := range []string{"Tethr", "tethr for Plex", "Zuno", "ZUNO Player", "My Zuno"} {
		if _, _, err := RegisterApp(ctx, db, accountID, name, nil, DeveloperTermsVersion); !errors.Is(err, ErrAppNameKept) {
			t.Errorf("%q: %v", name, err)
		}
	}
	_, row, err := RegisterApp(ctx, db, accountID, "Tether Box", nil, DeveloperTermsVersion)
	if err != nil {
		t.Fatal(err)
	}
	renamed := "Zuno"
	if _, err := UpdateApp(ctx, db, accountID, row.ID, AppChanges{Name: &renamed}); !errors.Is(err, ErrAppNameKept) {
		t.Errorf("renamed to Zuno: %v", err)
	}
}

func TestSuspendApp(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	caller, app, tokens := connectedProfile(t, db)

	suspended, err := SuspendApp(ctx, db, app.ClientID, "scraping lists")
	if err != nil {
		t.Fatal(err)
	}
	if suspended.Name != "Zuno" || suspended.Email != nil {
		t.Errorf("suspended = %+v", suspended)
	}
	if _, err := SuspendApp(ctx, db, app.ClientID, "again"); !errors.Is(err, ErrNoAppToSuspend) {
		t.Errorf("suspending twice: %v", err)
	}
	if _, err := TokenCaller(ctx, db, tokens.Access); !errors.Is(err, ErrInvalidGrant) {
		t.Errorf("access token while suspended: %v", err)
	}
	if _, err := RefreshTokens(ctx, db, app.ClientID, app.ClientSecret, tokens.Refresh); !errors.Is(err, ErrAppSuspended) {
		t.Errorf("refresh while suspended: %v", err)
	}
	if _, err := StartDeviceCode(ctx, db, app.ClientID); !errors.Is(err, ErrAppSuspended) || !errors.Is(err, ErrUnknownApp) {
		t.Errorf("device code while suspended: %v", err)
	}

	apps, err := AllApps(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	var found *AppSummary
	for i := range apps {
		if apps[i].ClientID == app.ClientID {
			found = &apps[i]
		}
	}
	if found == nil || found.SuspendedReason == nil || *found.SuspendedReason != "scraping lists" || found.Connections != 1 {
		t.Fatalf("listed app = %+v", found)
	}

	if _, err := RestoreApp(ctx, db, app.ClientID); err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreApp(ctx, db, app.ClientID); !errors.Is(err, ErrNoAppToRestore) {
		t.Errorf("restoring twice: %v", err)
	}
	again, err := TokenCaller(ctx, db, tokens.Access)
	if err != nil || again.GrantID != caller.GrantID {
		t.Errorf("access token after restore: %+v, %v", again, err)
	}
	if _, err := SuspendApp(ctx, db, "no-such-client", "x"); !errors.Is(err, ErrNoAppToSuspend) {
		t.Errorf("unknown client: %v", err)
	}
	if _, err := SuspendApp(ctx, db, app.ClientID, " "); !errors.Is(err, ErrSuspendReason) {
		t.Errorf("blank reason: %v", err)
	}
}

func TestBuiltInAppsCantBeSuspended(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	var clientID string
	if err := db.QueryRow(ctx, "SELECT client_id FROM apps WHERE built_in LIMIT 1").Scan(&clientID); err != nil {
		t.Fatal(err)
	}
	if _, err := SuspendApp(ctx, db, clientID, "test"); !errors.Is(err, ErrNoAppToSuspend) {
		t.Errorf("suspending a built-in app: %v", err)
	}
}

func TestSuspendedAppEdges(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	caller, app, tokens := connectedProfile(t, db)
	var accountID int64
	if err := db.QueryRow(ctx, "SELECT h.owner_account_id FROM profiles p JOIN households h ON h.id = p.household_id WHERE p.id = $1", caller.ProfileID).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	device, err := StartDeviceCode(ctx, db, app.ClientID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SuspendApp(ctx, db, app.ClientID, "test"); err != nil {
		t.Fatal(err)
	}
	if err := ApproveDevice(ctx, db, accountID, device.UserCode, caller.ProfileID); !errors.Is(err, ErrUnknownDevice) {
		t.Errorf("approving a code from a suspended app: %v", err)
	}
	if err := RevokeToken(ctx, db, app.ClientID, tokens.Refresh); err != nil {
		t.Fatalf("revoking while suspended: %v", err)
	}
	if _, err := RestoreApp(ctx, db, app.ClientID); err != nil {
		t.Fatal(err)
	}
	if _, err := RefreshTokens(ctx, db, app.ClientID, app.ClientSecret, tokens.Refresh); !errors.Is(err, ErrInvalidGrant) {
		t.Errorf("refresh token revoked during suspension still works: %v", err)
	}
	if _, err := db.Exec(ctx, "UPDATE apps SET suspended_at = now() WHERE client_id = $1", app.ClientID); err == nil {
		t.Error("suspended without a reason")
	}
}

func TestSuspendOwnedApp(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	accountID, _ := signedUpAccount(t, db)
	app, _, err := RegisterApp(ctx, db, accountID, "Test Player", nil, DeveloperTermsVersion)
	if err != nil {
		t.Fatal(err)
	}
	suspended, err := SuspendApp(ctx, db, app.ClientID, "scraping lists")
	if err != nil || suspended.Name != "Test Player" || suspended.Email == nil || *suspended.Email == "" {
		t.Fatalf("suspended = %+v, %v", suspended, err)
	}
	restored, err := RestoreApp(ctx, db, app.ClientID)
	if err != nil || restored.Name != suspended.Name || restored.Email == nil || *restored.Email != *suspended.Email {
		t.Errorf("restored = %+v, %v", restored, err)
	}
}

func TestDeveloperTerms(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	accountID, _ := signedUpAccount(t, db)
	if _, _, err := RegisterApp(ctx, db, accountID, "Old Terms", nil, "2026-11-10"); !errors.Is(err, ErrTermsChanged) {
		t.Errorf("registering on old terms: %v", err)
	}
	if _, _, err := RegisterApp(ctx, db, accountID, "No Terms", nil, ""); !errors.Is(err, ErrNoTerms) {
		t.Errorf("registering without terms: %v", err)
	}
	_, row, err := RegisterApp(ctx, db, accountID, "Test Player", nil, DeveloperTermsVersion)
	if err != nil {
		t.Fatal(err)
	}
	apps, err := ListApps(ctx, db, accountID)
	if err != nil || len(apps) != 1 || apps[0].TermsVersion == nil || *apps[0].TermsVersion != DeveloperTermsVersion {
		t.Fatalf("apps after registering = %+v, %v", apps, err)
	}

	if _, err := db.Exec(ctx, "UPDATE apps SET terms_version = '2026-11-10' WHERE id = $1", row.ID); err != nil {
		t.Fatal(err)
	}
	if apps, _ := ListApps(ctx, db, accountID); *apps[0].TermsVersion != "2026-11-10" {
		t.Fatalf("version after the terms change = %v", *apps[0].TermsVersion)
	}
	if err := AcceptDeveloperTerms(ctx, db, accountID, row.ID, "2026-11-10"); !errors.Is(err, ErrTermsChanged) {
		t.Errorf("accepting old terms: %v", err)
	}
	other, _ := signedUpOther(t, db)
	if err := AcceptDeveloperTerms(ctx, db, other, row.ID, DeveloperTermsVersion); !errors.Is(err, ErrNotFound) {
		t.Errorf("accepting for someone else's app: %v", err)
	}
	if err := AcceptDeveloperTerms(ctx, db, accountID, row.ID, DeveloperTermsVersion); err != nil {
		t.Fatal(err)
	}
	if apps, _ := ListApps(ctx, db, accountID); *apps[0].TermsVersion != DeveloperTermsVersion {
		t.Errorf("version after accepting = %v", *apps[0].TermsVersion)
	}
	var n int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM app_terms_acceptances WHERE app_id = $1", row.ID).Scan(&n); err != nil || n != 2 {
		t.Errorf("acceptances kept = %d, %v", n, err)
	}
}

func TestWebsiteTermsVersion(t *testing.T) {
	src, err := os.ReadFile("../../web/src/developerTerms.ts")
	if err != nil {
		t.Fatal(err)
	}
	if want := "developerTermsVersion = '" + DeveloperTermsVersion + "'"; !strings.Contains(string(src), want) {
		t.Errorf("web/src/developerTerms.ts should have %s", want)
	}
}
