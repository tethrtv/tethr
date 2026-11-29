package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/tethrtv/tethr/internal/core"
	"github.com/tethrtv/tethr/internal/mail"
	"github.com/tethrtv/tethr/internal/store"
)

var (
	noSuchApp    = problem("not_found", "You don’t have an app with that ID.")
	termsChanged = problem("terms_changed", "The developer terms have changed. Reload this page, read them again, then try once more.")
	noTerms      = problem("terms_not_accepted", "Agree to the developer terms first.")
)

func (s *Server) ListApps(ctx context.Context, _ ListAppsRequestObject) (ListAppsResponseObject, error) {
	accountID, _, ok, err := s.signedIn(ctx)
	if !ok {
		return ListApps401JSONResponse{notSignedIn}, err
	}
	apps, err := core.ListApps(ctx, s.DB, accountID)
	if err != nil {
		return nil, err
	}
	out := make(ListApps200JSONResponse, 0, len(apps))
	for _, a := range apps {
		out = append(out, DeveloperApp{
			Id:              a.ID,
			Name:            a.Name,
			ClientId:        a.ClientID,
			RedirectUris:    a.RedirectUris,
			Connections:     a.Connections,
			CreatedAt:       a.CreatedAt,
			SuspendedAt:     a.SuspendedAt,
			SuspendedReason: a.SuspendedReason,
			TermsVersion:    a.TermsVersion,
			TermsUpToDate:   upToDate(a.TermsVersion),
		})
	}
	return out, nil
}

func (s *Server) RegisterApp(ctx context.Context, req RegisterAppRequestObject) (RegisterAppResponseObject, error) {
	accountID, _, ok, err := s.signedIn(ctx)
	if !ok {
		return RegisterApp401JSONResponse(notSignedIn), err
	}
	app, row, err := core.RegisterApp(ctx, s.DB, accountID, req.Body.Name, value(req.Body.RedirectUris), req.Body.TermsVersion)
	if errors.Is(err, core.ErrTermsChanged) {
		return RegisterApp409JSONResponse(termsChanged), nil
	}
	if errors.Is(err, core.ErrNoTerms) {
		return RegisterApp400JSONResponse{noTerms}, nil
	}
	if errors.Is(err, core.ErrTooManyApps) {
		return RegisterApp409JSONResponse(problem("too_many_apps", "You can register up to 10 apps. Revoke one you don’t use first.")), nil
	}
	if p, ok := appProblem(err); ok {
		return RegisterApp400JSONResponse{p}, nil
	}
	if err != nil {
		return nil, err
	}
	return RegisterApp201JSONResponse{App: toDeveloperApp(row, 0), ClientSecret: app.ClientSecret}, nil
}

func (s *Server) UpdateApp(ctx context.Context, req UpdateAppRequestObject) (UpdateAppResponseObject, error) {
	accountID, _, ok, err := s.signedIn(ctx)
	if !ok {
		return UpdateApp401JSONResponse(notSignedIn), err
	}
	row, err := core.UpdateApp(ctx, s.DB, accountID, req.Id, core.AppChanges{Name: req.Body.Name, RedirectURIs: req.Body.RedirectUris})
	if errors.Is(err, core.ErrNotFound) {
		return UpdateApp404JSONResponse(noSuchApp), nil
	}
	if p, ok := appProblem(err); ok {
		return UpdateApp400JSONResponse{p}, nil
	}
	if err != nil {
		return nil, err
	}
	apps, err := core.ListApps(ctx, s.DB, accountID)
	if err != nil {
		return nil, err
	}
	var connections int64
	for _, a := range apps {
		if a.ID == row.ID {
			connections = a.Connections
		}
	}
	return UpdateApp200JSONResponse(toDeveloperApp(row, connections)), nil
}

func (s *Server) RevokeApp(ctx context.Context, req RevokeAppRequestObject) (RevokeAppResponseObject, error) {
	accountID, _, ok, err := s.signedIn(ctx)
	if !ok {
		return RevokeApp401JSONResponse{notSignedIn}, err
	}
	err = core.RevokeApp(ctx, s.DB, accountID, req.Id)
	if errors.Is(err, core.ErrNotFound) {
		return RevokeApp404JSONResponse(noSuchApp), nil
	}
	if err != nil {
		return nil, err
	}
	return RevokeApp204Response{}, nil
}

func (s *Server) NewAppSecret(ctx context.Context, req NewAppSecretRequestObject) (NewAppSecretResponseObject, error) {
	accountID, _, ok, err := s.signedIn(ctx)
	if !ok {
		return NewAppSecret401JSONResponse{notSignedIn}, err
	}
	secret, err := core.NewAppSecret(ctx, s.DB, accountID, req.Id)
	if errors.Is(err, core.ErrNotFound) {
		return NewAppSecret404JSONResponse(noSuchApp), nil
	}
	if err != nil {
		return nil, err
	}
	return NewAppSecret200JSONResponse{ClientSecret: secret}, nil
}

func (s *Server) AcceptDeveloperTerms(ctx context.Context, req AcceptDeveloperTermsRequestObject) (AcceptDeveloperTermsResponseObject, error) {
	accountID, _, ok, err := s.signedIn(ctx)
	if !ok {
		return AcceptDeveloperTerms401JSONResponse(notSignedIn), err
	}
	err = core.AcceptDeveloperTerms(ctx, s.DB, accountID, req.Id, req.Body.Version)
	switch {
	case errors.Is(err, core.ErrTermsChanged):
		return AcceptDeveloperTerms409JSONResponse(termsChanged), nil
	case errors.Is(err, core.ErrNoTerms):
		return AcceptDeveloperTerms400JSONResponse{noTerms}, nil
	case errors.Is(err, core.ErrNotFound):
		return AcceptDeveloperTerms404JSONResponse(noSuchApp), nil
	case err != nil:
		return nil, err
	}
	return AcceptDeveloperTerms204Response{}, nil
}

func appProblem(err error) (ProblemJSONResponse, bool) {
	switch {
	case errors.Is(err, core.ErrAppName):
		return problem("invalid_name", "Give the app a name of up to 60 characters."), true
	case errors.Is(err, core.ErrAppNameKept):
		return problem("name_kept", "Names with Tethr or Zuno in them are kept for those apps. Choose another name."), true
	case errors.Is(err, core.ErrRedirectURI):
		return problem("invalid_redirect", "Sign-in can return to an https address, a custom scheme like myplayer://callback, or http on localhost. Up to 10 of them."), true
	}
	return ProblemJSONResponse{}, false
}

func toDeveloperApp(a store.App, connections int64) DeveloperApp {
	return DeveloperApp{
		Id:              a.ID,
		Name:            a.Name,
		ClientId:        a.ClientID,
		RedirectUris:    a.RedirectUris,
		Connections:     connections,
		CreatedAt:       a.CreatedAt,
		SuspendedAt:     a.SuspendedAt,
		SuspendedReason: a.SuspendedReason,
		TermsVersion:    a.TermsVersion,
		TermsUpToDate:   upToDate(a.TermsVersion),
	}
}

func upToDate(version *string) bool {
	return version != nil && *version == core.DeveloperTermsVersion
}

const appEmailFooter = "We email you whenever we suspend one of your apps or lift a suspension."

func SuspendedAppEmail(appURL, to, name, reason string) (mail.Message, error) {
	reason = strings.TrimRight(strings.TrimSpace(reason), ".")
	return appEmail(to, appURL, "We’ve suspended your app",
		fmt.Sprintf("%s can’t connect to Tethr for now.", name),
		fmt.Sprintf("We’ve suspended %s under the developer terms: %s. People can’t connect it or use it until the suspension is lifted. Its connections haven’t been deleted, so everything comes back once it’s lifted.", name, reason),
		"Read the developer terms", appURL+"/developer-terms",
		"If you think we got this wrong, or once it’s sorted, reply to this email and we’ll look again.")
}

func RestoredAppEmail(appURL, to, name string) (mail.Message, error) {
	return appEmail(to, appURL, "Your app can connect again",
		fmt.Sprintf("We’ve lifted the suspension on %s.", name),
		fmt.Sprintf("We’ve lifted the suspension on %s. Its connections work again, and new people can connect it.", name),
		"See your apps", appURL+"/developers",
		"If anything still isn’t working, reply to this email.")
}

func appEmail(to, appURL, title, preview, lead, button, link, note string) (mail.Message, error) {
	data := struct{ Title, Preview, Lead, Button, Link, Note, Footer, AppURL, Image, ImageAlt string }{
		Title: title, Preview: preview, Lead: lead, Button: button, Link: link, Note: note, Footer: appEmailFooter, AppURL: appURL,
	}
	var html bytes.Buffer
	if err := emails.ExecuteTemplate(&html, "notice.html", data); err != nil {
		return mail.Message{}, err
	}
	text := fmt.Sprintf("%s\n\n%s\n\n%s\n\n%s\n", title, lead, note, link)
	return mail.Message{To: to, Subject: title, Text: text, HTML: html.String()}, nil
}
