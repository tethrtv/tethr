package api

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/tethrtv/tethr/internal/core"
	"github.com/tethrtv/tethr/internal/mdblist"
	"github.com/tethrtv/tethr/internal/simklexport"
	"github.com/tethrtv/tethr/internal/traktexport"
)

const maxUpload = 100 << 20

// Each upload is held and parsed in memory, so only a couple are read at once.
var parsing = make(chan struct{}, 2)

var tooManyRows = problem("too_big", "Exports with up to 200,000 entries can be imported.")

func (s *Server) profileCaller(ctx context.Context, profileID *int64) (core.Caller, bool, error) {
	if _, bearer := ctx.Value(bearerKey).(string); bearer || profileID == nil {
		return s.caller(ctx)
	}
	accountID, _, ok, err := s.signedIn(ctx)
	if !ok {
		return core.Caller{}, false, err
	}
	c, err := core.HouseholdCaller(ctx, s.DB, accountID, *profileID)
	if errors.Is(err, core.ErrNotFound) {
		return core.Caller{}, true, err
	}
	return c, err == nil, err
}

func toImport(i core.Import) Import {
	count := func(c core.ImportCount) ImportCount {
		return ImportCount{Total: c.Total, Added: c.Added, Skipped: c.Skipped, Unmatched: c.Unmatched}
	}
	lists := make([]ImportListSummary, 0, len(i.Summary.Lists))
	for _, l := range i.Summary.Lists {
		lists = append(lists, ImportListSummary{
			Name:      l.Name,
			Privacy:   ImportListSummaryPrivacy(cmp.Or(l.Privacy, "private")),
			Total:     l.Total,
			Added:     l.Added,
			Skipped:   l.Skipped,
			Unmatched: l.Unmatched,
			Full:      l.Full,
			Existing:  l.Existing,
			Snapshot:  l.Snapshot,
			Chosen:    l.Chosen,
			Created:   l.Created,
		})
	}
	return Import{
		Id:        i.ID,
		Source:    ImportSource(i.Source),
		Filename:  i.Filename,
		Status:    ImportStatus(i.Status),
		CreatedAt: i.CreatedAt,
		AppliedAt: i.AppliedAt,
		UndoneAt:  i.UndoneAt,
		Summary: ImportSummary{
			History:     count(i.Summary.History),
			Watchlist:   count(i.Summary.Watchlist),
			Playback:    count(i.Summary.Playback),
			Ratings:     count(i.Summary.Ratings),
			Hidden:      count(i.Summary.Hidden),
			Collection:  count(i.Summary.Collection),
			ListEntries: count(i.Summary.ListEntries),
			Lists:       lists,
			ListRoom:    i.Summary.ListRoom,
			Unmatched:   i.Summary.Unmatched,
		},
	}
}

func (s *Server) ListImports(ctx context.Context, req ListImportsRequestObject) (ListImportsResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return ListImports404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return ListImports401JSONResponse{notConnected}, err
	}
	imports, err := core.Imports(ctx, s.DB, c.ProfileID)
	if err != nil {
		return nil, err
	}
	out := make(ListImports200JSONResponse, 0, len(imports))
	for _, i := range imports {
		out = append(out, toImport(i))
	}
	return out, nil
}

func (s *Server) CreateImport(ctx context.Context, req CreateImportRequestObject) (CreateImportResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return CreateImport404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return CreateImport401JSONResponse(notConnected), err
	}
	if req.JSONBody != nil {
		if req.JSONBody.Source != NewImportSourceLetterboxd && req.JSONBody.Source != NewImportSourceTvtime {
			return CreateImport400JSONResponse{problem("unknown_source", "Only Letterboxd and TV Time exports are sent as JSON.")}, nil
		}
		for _, r := range value(req.JSONBody.Ratings) {
			if n := value(r.Rating); n < 1 || n > 10 {
				return CreateImport400JSONResponse{problem("invalid_rating", "Ratings go from 1 to 10.")}, nil
			}
		}
		return s.createImport(ctx, c.ProfileID, string(req.JSONBody.Source), value(req.Params.Filename), matchedImport(*req.JSONBody))
	}
	if req.Body == nil {
		return CreateImport400JSONResponse{problem("not_an_export", "Send the export as a zip with Content-Type application/zip, or as JSON once it’s matched.")}, nil
	}
	select {
	case parsing <- struct{}{}:
		defer func() { <-parsing }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	body, err := io.ReadAll(io.LimitReader(req.Body, maxUpload+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxUpload {
		return CreateImport413JSONResponse(problem("too_big", "Exports up to 100 MB can be imported.")), nil
	}
	source, file, err := readExport(body)
	var traktBad traktexport.BadFileError
	var simklBad simklexport.BadFileError
	switch {
	case errors.Is(err, core.ErrTooManyRows):
		return CreateImport413JSONResponse(tooManyRows), nil
	case errors.Is(err, core.ErrTooBig):
		return CreateImport413JSONResponse(problem("too_big", "That export is too big to import once it’s unzipped.")), nil
	case errors.Is(err, simklexport.ErrNotAnExport):
		return CreateImport400JSONResponse{problem("not_an_export", "That isn’t an export file Tethr can read. Download the zip from your old tracker’s settings and send it as it is.")}, nil
	case errors.As(err, &traktBad):
		return CreateImport400JSONResponse{problem("unreadable_export", traktBad.Name+" in that export couldn’t be read. Try downloading the export again.")}, nil
	case errors.As(err, &simklBad):
		return CreateImport400JSONResponse{problem("unreadable_export", simklBad.Name+" in that backup couldn’t be read. Try downloading the backup again.")}, nil
	case err != nil:
		return nil, err
	}
	return s.createImport(ctx, c.ProfileID, source, value(req.Params.Filename), file)
}

func (s *Server) createImport(ctx context.Context, profileID int64, source, filename string, file core.ImportFile) (CreateImportResponseObject, error) {
	imp, err := core.CreateImport(ctx, s.DB, profileID, source, strings.TrimSpace(filename), file)
	switch {
	case errors.Is(err, core.ErrEmptyImport):
		return CreateImport400JSONResponse{problem("empty_export", "That export has no history, watchlist, resume points, ratings or hidden items Tethr can match.")}, nil
	case errors.Is(err, core.ErrTooManyRows):
		return CreateImport413JSONResponse(tooManyRows), nil
	case errors.Is(err, core.ErrImportBusy):
		return CreateImport409JSONResponse(problem("import_running", "An import is already running for this profile. Try again when it’s finished.")), nil
	case err != nil:
		return nil, err
	}
	return CreateImport201JSONResponse(toImport(imp)), nil
}

func (s *Server) ImportMDBList(ctx context.Context, req ImportMDBListRequestObject) (ImportMDBListResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return ImportMDBList404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return ImportMDBList401JSONResponse(notConnected), err
	}
	key := strings.TrimSpace(req.Body.Key)
	if key == "" {
		return ImportMDBList400JSONResponse{problem("bad_key", "Paste the API key from your MDBList preferences.")}, nil
	}
	if s.MDBList == nil {
		return ImportMDBList503JSONResponse(problem("unavailable", "Importing from MDBList isn’t set up on this server.")), nil
	}
	select {
	case parsing <- struct{}{}:
		defer func() { <-parsing }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	fetching, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	file, err := s.MDBList(fetching, key)
	switch {
	case errors.Is(err, mdblist.ErrBadKey):
		return ImportMDBList400JSONResponse{problem("bad_key", "MDBList didn’t accept that API key. Copy it again from your MDBList preferences.")}, nil
	case errors.Is(err, mdblist.ErrLimited):
		return ImportMDBList429JSONResponse(problem("mdblist_limit", "Your MDBList account has reached its API limit for now. Try again later.")), nil
	case errors.Is(err, core.ErrTooManyRows):
		s.Log.Warn("mdblist import too big", "err", err)
		return ImportMDBList413JSONResponse(tooManyRows), nil
	case errors.Is(err, mdblist.ErrUnavailable):
		s.Log.Warn("mdblist import", "err", err)
		return ImportMDBList503JSONResponse(problem("mdblist_unavailable", "MDBList didn’t answer properly. Try again in a few minutes.")), nil
	case err != nil:
		return nil, err
	}
	res, err := s.createImport(ctx, c.ProfileID, "mdblist", "MDBList", file)
	if err != nil {
		return nil, err
	}
	switch r := res.(type) {
	case CreateImport201JSONResponse:
		return ImportMDBList201JSONResponse(r), nil
	case CreateImport400JSONResponse:
		r.Message = "Your MDBList account has no plays, watchlist, resume points, ratings, dropped shows or lists Tethr can match."
		return ImportMDBList400JSONResponse(r), nil
	case CreateImport409JSONResponse:
		return ImportMDBList409JSONResponse(r), nil
	case CreateImport413JSONResponse:
		return ImportMDBList413JSONResponse(r), nil
	}
	return nil, errors.New("unexpected import response")
}

func matchedImport(in NewImport) core.ImportFile {
	items := func(list *[]ImportedItem, section string) []core.ImportItem {
		var out []core.ImportItem
		for _, i := range value(list) {
			item := core.ImportItem{Ref: core.Ref{Kind: string(i.Type)}, Label: i.Label, At: i.At, Rating: int16(value(i.Rating)), Notes: value(i.Notes), Section: section}
			if i.Tethr != nil && *i.Tethr > 0 {
				item.Ref.IDs.Tethr = *i.Tethr
			}
			if i.Tmdb != nil && *i.Tmdb > 0 {
				item.Ref.IDs.TMDB = int64(*i.Tmdb)
			}
			if i.Tvdb != nil && *i.Tvdb > 0 {
				item.Ref.IDs.TVDB = int64(*i.Tvdb)
			}
			if i.Imdb != nil {
				item.Ref.IDs.IMDB = *i.Imdb
			}
			if i.Type == ImportedItemTypeEpisode {
				item.Ref.Show, item.Ref.IDs = item.Ref.IDs, core.IDs{}
				item.Ref.Season, item.Ref.Number = i.Season, i.Number
			}
			if i.Precision != nil && *i.Precision == ImportedItemPrecisionDay {
				item.Precision = "day"
			}
			out = append(out, item)
		}
		return out
	}
	var lists []core.ImportList
	for _, l := range value(in.Lists) {
		lists = append(lists, core.ImportList{Name: l.Name, Description: value(l.Description), Items: items(&l.Items, "")})
	}
	return core.ImportFile{History: items(in.History, ""), Watchlist: items(in.Watchlist, ""), Ratings: items(in.Ratings, ""), Hidden: items(in.Dropped, "dropped"), Lists: lists}
}

func readExport(body []byte) (string, core.ImportFile, error) {
	file, err := traktexport.Read(bytes.NewReader(body), int64(len(body)))
	if !errors.Is(err, traktexport.ErrNotAnExport) {
		return "trakt", file, err
	}
	file, err = simklexport.Read(bytes.NewReader(body), int64(len(body)))
	return "simkl", file, err
}

func (s *Server) GetImport(ctx context.Context, req GetImportRequestObject) (GetImportResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return GetImport404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return GetImport401JSONResponse{notConnected}, err
	}
	imp, err := core.ImportByID(ctx, s.DB, c.ProfileID, req.Id)
	if errors.Is(err, core.ErrNotFound) {
		return GetImport404JSONResponse(noSuchImport), nil
	}
	if err != nil {
		return nil, err
	}
	return GetImport200JSONResponse(toImport(imp)), nil
}

var noSuchImport = problem("not_found", "There’s no import with that ID.")

func (s *Server) ApplyImport(ctx context.Context, req ApplyImportRequestObject) (ApplyImportResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return ApplyImport404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return ApplyImport401JSONResponse(notConnected), err
	}
	var lists []int
	if req.Body != nil && req.Body.Lists != nil {
		lists = append([]int{}, *req.Body.Lists...)
	}
	imp, err := core.QueueImport(ctx, s.DB, c.ProfileID, req.Id, lists)
	switch {
	case errors.Is(err, core.ErrNotFound):
		return ApplyImport404JSONResponse(problem("not_found", "There’s no import with that ID waiting to be applied. Imports are kept for 24 hours.")), nil
	case errors.Is(err, core.ErrImportLists):
		return ApplyImport400JSONResponse{problem("unknown_list", "One of those positions isn’t in this import’s lists. Positions start at 0.")}, nil
	case errors.Is(err, core.ErrTooManyLists):
		return ApplyImport422JSONResponse(problem("too_many_lists", "A profile can have up to 100 lists. Choose fewer lists, or delete some first.")), nil
	}
	if err != nil {
		return nil, err
	}
	return ApplyImport202JSONResponse(toImport(imp)), nil
}

func (s *Server) UndoImport(ctx context.Context, req UndoImportRequestObject) (UndoImportResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return UndoImport404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return UndoImport401JSONResponse{notConnected}, err
	}
	imp, err := core.UndoImport(ctx, s.DB, c.ProfileID, req.Id)
	if errors.Is(err, core.ErrNotFound) {
		return UndoImport404JSONResponse(problem("not_found", "There’s no applied import with that ID from the last 30 days.")), nil
	}
	if err != nil {
		return nil, err
	}
	return UndoImport200JSONResponse(toImport(imp)), nil
}

func (s *Server) ListRatings(ctx context.Context, req ListRatingsRequestObject) (ListRatingsResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return ListRatings404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return ListRatings401JSONResponse{notConnected}, err
	}
	kind := ""
	if req.Params.Type != nil {
		kind = string(*req.Params.Type)
	}
	var ratings []int16
	for _, r := range value(req.Params.Rating) {
		ratings = append(ratings, int16(r))
	}
	entries, err := core.Ratings(ctx, s.DB, c.ProfileID, kind, ratings)
	if err != nil {
		return nil, err
	}
	out := make(ListRatings200JSONResponse, 0, len(entries))
	for _, e := range entries {
		out = append(out, Rating{Id: e.ID, Rating: int(e.Rating), RatedAt: e.At, Item: toItem(ctx, e.Item)})
	}
	return out, nil
}

func (s *Server) Rate(ctx context.Context, req RateRequestObject) (RateResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return Rate404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return Rate401JSONResponse(notConnected), err
	}
	ratings := make([]core.Rating, 0, len(req.Body.Items))
	for _, r := range req.Body.Items {
		if r.Rating < 1 || r.Rating > 10 {
			return Rate400JSONResponse{problem("invalid_rating", "Ratings go from 1 to 10.")}, nil
		}
		ratings = append(ratings, core.Rating{Ref: fromRef(r.Item), Rating: int16(r.Rating), At: r.RatedAt})
	}
	result, err := core.Rate(ctx, s.DB, c.ProfileID, ratings)
	if err != nil {
		return nil, err
	}
	return Rate200JSONResponse(SyncResult{Added: total(result.Added), Existing: total(result.Existing), NotFound: toRefs(result.NotFound)}), nil
}

func (s *Server) RemoveRating(ctx context.Context, req RemoveRatingRequestObject) (RemoveRatingResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return RemoveRating404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return RemoveRating401JSONResponse{notConnected}, err
	}
	err = core.RemoveRating(ctx, s.DB, c.ProfileID, req.Id)
	if errors.Is(err, core.ErrNotFound) {
		return RemoveRating404JSONResponse(problem("not_found", "There’s no rating with that ID.")), nil
	}
	if err != nil {
		return nil, err
	}
	return RemoveRating204Response{}, nil
}
