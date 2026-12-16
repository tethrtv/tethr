package api

import (
	"context"
	"errors"
	"strings"

	"github.com/tethrtv/tethr/internal/core"
)

func (s *Server) GetCalendar(ctx context.Context, req GetCalendarRequestObject) (GetCalendarResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return GetCalendar404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return GetCalendar401JSONResponse{notConnected}, err
	}
	token, err := core.CalendarToken(ctx, s.DB, c.ProfileID)
	if err != nil {
		return nil, err
	}
	return GetCalendar200JSONResponse(s.calendarLink(token)), nil
}

func (s *Server) ResetCalendar(ctx context.Context, req ResetCalendarRequestObject) (ResetCalendarResponseObject, error) {
	if _, bearer := ctx.Value(bearerKey).(string); bearer {
		return ResetCalendar403JSONResponse(problem("website_only", "Only Tethr’s website can reset the calendar link.")), nil
	}
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return ResetCalendar404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return ResetCalendar401JSONResponse{notConnected}, err
	}
	token, err := core.ResetCalendarToken(ctx, s.DB, c.ProfileID)
	if err != nil {
		return nil, err
	}
	return ResetCalendar200JSONResponse(s.calendarLink(token)), nil
}

func (s *Server) calendarLink(token string) CalendarLink {
	url := strings.TrimRight(s.APIURL, "/") + "/calendar/" + token + ".ics"
	_, rest, _ := strings.Cut(url, "://")
	return CalendarLink{Url: url, Webcal: "webcal://" + rest}
}
