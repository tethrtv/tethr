package api

import (
	"context"
	"errors"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/tethrtv/tethr/internal/core"
	"github.com/tethrtv/tethr/internal/store"
)

var (
	ownHousehold = problem("own_household", "Profiles in your own household can’t be followed. You already see what they share with the household.")
	followKids   = problem("outside_household", "Kids and guest profiles can’t follow or be followed outside their household.")
	noSuchTitle  = problem("not_found", "There’s no film or show with that ID.")
)

func date(t time.Time) openapi_types.Date {
	return openapi_types.Date{Time: t}
}

func toSharing(p store.Profile) ProfileSharing {
	sh := core.ProfileSharing(p)
	return ProfileSharing{Recent: ListPrivacy(sh.Recent), Ratings: ListPrivacy(sh.Ratings), Favourites: ListPrivacy(sh.Favourites), Year: ListPrivacy(sh.Year)}
}

func sharingChanges(c *SharingChanges) core.SharingChanges {
	if c == nil {
		return core.SharingChanges{}
	}
	text := func(p *ListPrivacy) *string {
		if p == nil {
			return nil
		}
		s := string(*p)
		return &s
	}
	return core.SharingChanges{Recent: text(c.Recent), Ratings: text(c.Ratings), Favourites: text(c.Favourites), Year: text(c.Year)}
}

func (s *Server) addSections(ctx context.Context, page core.PublicProfile, out *GetUser200JSONResponse) {
	if page.Recent != nil {
		recent := make([]UserPlay, 0, len(page.Recent))
		for _, p := range page.Recent {
			recent = append(recent, UserPlay{Item: toItem(ctx, p.Item), Day: date(p.Day)})
		}
		out.Recent = &recent
	}
	if page.Ratings != nil {
		ratings := make([]UserRating, 0, len(page.Ratings))
		for _, r := range page.Ratings {
			ratings = append(ratings, UserRating{Item: toItem(ctx, r.Item), Rating: int(r.Rating), Day: date(r.Day)})
		}
		out.Ratings = &ratings
	}
	if page.Favourites != nil {
		favourites := make([]Item, 0, len(page.Favourites))
		for _, i := range page.Favourites {
			favourites = append(favourites, toItem(ctx, i))
		}
		out.Favourites = &favourites
	}
	if page.Years != nil {
		years := page.Years
		out.Years = &years
	}
}

func toPeople(people []core.Person) []Follower {
	out := make([]Follower, 0, len(people))
	for _, p := range people {
		out = append(out, Follower{Username: p.Username, Name: optionalString(p.Name), FollowedAt: p.FollowedAt})
	}
	return out
}

func (s *Server) FollowUser(ctx context.Context, req FollowUserRequestObject) (FollowUserResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return FollowUser404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return FollowUser401JSONResponse{notConnected}, err
	}
	err = core.FollowProfile(ctx, s.DB, c.ProfileID, req.Username)
	switch {
	case errors.Is(err, core.ErrNotFound):
		return FollowUser404JSONResponse(noSuchUser), nil
	case errors.Is(err, core.ErrFollowYourself):
		return FollowUser409JSONResponse(ownHousehold), nil
	case errors.Is(err, core.ErrOutsideHousehold):
		return FollowUser403JSONResponse(followKids), nil
	case err != nil:
		return nil, err
	}
	return FollowUser204Response{}, nil
}

func (s *Server) UnfollowUser(ctx context.Context, req UnfollowUserRequestObject) (UnfollowUserResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return UnfollowUser404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return UnfollowUser401JSONResponse{notConnected}, err
	}
	err = core.UnfollowProfile(ctx, s.DB, c.ProfileID, req.Username)
	switch {
	case errors.Is(err, core.ErrNotFound):
		return UnfollowUser404JSONResponse(noSuchUser), nil
	case err != nil:
		return nil, err
	}
	return UnfollowUser204Response{}, nil
}

func (s *Server) GetUserYear(ctx context.Context, req GetUserYearRequestObject) (GetUserYearResponseObject, error) {
	viewer, ok, err := s.reader(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return GetUserYear404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return GetUserYear401JSONResponse{notConnected}, err
	}
	if req.Year == core.AllTime {
		return GetUserYear404JSONResponse(problem("not_found", "There’s no year 0. All time is at /v1/users/{username}/stats.")), nil
	}
	y, err := core.UserYear(ctx, s.DB, viewer, req.Username, req.Year, time.Now())
	switch {
	case errors.Is(err, core.ErrNotFound):
		return GetUserYear404JSONResponse(problem("not_found", "There’s nobody with that username, or that year hasn’t started.")), nil
	case errors.Is(err, core.ErrOutsideHousehold):
		return GetUserYear403JSONResponse(outsideHousehold), nil
	case errors.Is(err, core.ErrNotShown):
		return GetUserYear403JSONResponse(problem("not_shown", "Their year isn’t shown to you.")), nil
	case err != nil:
		return nil, err
	}
	return GetUserYear200JSONResponse(toYear(ctx, y)), nil
}

func (s *Server) GetUserAllTime(ctx context.Context, req GetUserAllTimeRequestObject) (GetUserAllTimeResponseObject, error) {
	viewer, ok, err := s.reader(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return GetUserAllTime404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return GetUserAllTime401JSONResponse{notConnected}, err
	}
	ctx, cancel := context.WithTimeout(ctx, allTimeLimit)
	defer cancel()
	y, err := core.UserYear(ctx, s.DB, viewer, req.Username, core.AllTime, time.Now())
	switch {
	case errors.Is(err, core.ErrNotFound):
		return GetUserAllTime404JSONResponse(problem("not_found", "There’s nobody with that username.")), nil
	case errors.Is(err, core.ErrOutsideHousehold):
		return GetUserAllTime403JSONResponse(outsideHousehold), nil
	case errors.Is(err, core.ErrNotShown):
		return GetUserAllTime403JSONResponse(problem("not_shown", "Their stats aren’t shown to you.")), nil
	case err != nil:
		return nil, err
	}
	return GetUserAllTime200JSONResponse(toYear(ctx, y)), nil
}

func (s *Server) ListFollowing(ctx context.Context, req ListFollowingRequestObject) (ListFollowingResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return ListFollowing404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return ListFollowing401JSONResponse{notConnected}, err
	}
	people, err := core.Following(ctx, s.DB, c.ProfileID)
	if err != nil {
		return nil, err
	}
	return ListFollowing200JSONResponse(toPeople(people)), nil
}

func (s *Server) ListProfileFollowers(ctx context.Context, req ListProfileFollowersRequestObject) (ListProfileFollowersResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return ListProfileFollowers404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return ListProfileFollowers401JSONResponse{notConnected}, err
	}
	people, err := core.Followers(ctx, s.DB, c.ProfileID)
	if err != nil {
		return nil, err
	}
	return ListProfileFollowers200JSONResponse(toPeople(people)), nil
}

func (s *Server) RemoveFollower(ctx context.Context, req RemoveFollowerRequestObject) (RemoveFollowerResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return RemoveFollower404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return RemoveFollower401JSONResponse{notConnected}, err
	}
	err = core.RemoveFollower(ctx, s.DB, c.ProfileID, req.Username)
	switch {
	case errors.Is(err, core.ErrNotFound):
		return RemoveFollower404JSONResponse(noSuchUser), nil
	case err != nil:
		return nil, err
	}
	return RemoveFollower204Response{}, nil
}

func (s *Server) GetFollowingActivity(ctx context.Context, req GetFollowingActivityRequestObject) (GetFollowingActivityResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return GetFollowingActivity404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return GetFollowingActivity401JSONResponse{notConnected}, err
	}
	activity, err := core.FollowingActivity(ctx, s.DB, c.ProfileID, time.Now())
	if err != nil {
		return nil, err
	}
	out := make(GetFollowingActivity200JSONResponse, 0, len(activity))
	for _, a := range activity {
		f := FollowedActivity{Username: a.Person.Username, Name: optionalString(a.Person.Name), Kind: FollowedActivityKindPlay, Item: toItem(ctx, a.Item), Day: date(a.Day)}
		if a.Rating > 0 {
			rating := int(a.Rating)
			f.Kind, f.Rating = FollowedActivityKindRating, &rating
		}
		out = append(out, f)
	}
	return out, nil
}

func (s *Server) ListKeptOffProfile(ctx context.Context, req ListKeptOffProfileRequestObject) (ListKeptOffProfileResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return ListKeptOffProfile404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return ListKeptOffProfile401JSONResponse{notConnected}, err
	}
	kept, err := core.KeptOffProfile(ctx, s.DB, c.ProfileID)
	if err != nil {
		return nil, err
	}
	out := make(ListKeptOffProfile200JSONResponse, 0, len(kept))
	for _, k := range kept {
		out = append(out, KeptOff{Item: toItem(ctx, k.Item), KeptAt: k.At})
	}
	return out, nil
}

func (s *Server) KeepOffProfile(ctx context.Context, req KeepOffProfileRequestObject) (KeepOffProfileResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return KeepOffProfile404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return KeepOffProfile401JSONResponse{notConnected}, err
	}
	err = core.KeepOffProfile(ctx, s.DB, c.ProfileID, req.Id)
	switch {
	case errors.Is(err, core.ErrNotFound):
		return KeepOffProfile404JSONResponse(noSuchTitle), nil
	case err != nil:
		return nil, err
	}
	return KeepOffProfile204Response{}, nil
}

func (s *Server) PutBackOnProfile(ctx context.Context, req PutBackOnProfileRequestObject) (PutBackOnProfileResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return PutBackOnProfile404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return PutBackOnProfile401JSONResponse{notConnected}, err
	}
	if err := core.PutBackOnProfile(ctx, s.DB, c.ProfileID, req.Id); err != nil {
		return nil, err
	}
	return PutBackOnProfile204Response{}, nil
}
