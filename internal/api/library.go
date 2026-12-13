package api

import (
	"context"
	"errors"

	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/tethrtv/tethr/internal/core"
)

var (
	shelvesKids     = problem("read_only", "Kids and guest profiles can see the library but not change it. Switch to another profile to add or remove things.")
	badLibraryQuery = problem("invalid_query", "That isn’t a type, format, shelf, order or letter the library knows, or the search or page size is out of range.")
	noSuchCopy      = problem("not_found", "There’s no copy with that ID in this household.")
)

func copyDetails(c CopyDetails) core.CopyChanges {
	return core.CopyChanges{
		Media:      string(c.MediaType),
		Resolution: string(value(c.Resolution)),
		HDR:        string(value(c.Hdr)),
		Audio:      string(value(c.Audio)),
		Channels:   string(value(c.AudioChannels)),
		Is3D:       value(c.N3d),
	}
}

func optionalText[T ~string](p *T) *T {
	if p == nil || *p == "" {
		return nil
	}
	return p
}

func toLibraryEntry(ctx context.Context, e core.LibraryEntry) LibraryEntry {
	genres := append([]string{}, e.Genres...)
	out := LibraryEntry{Item: toItem(ctx, e.Item), Genres: &genres, AddedAt: e.AddedAt, Plays: e.Plays, Copies: make([]LibraryCopy, 0, len(e.Copies))}
	if e.Paused != nil {
		paused := float32(*e.Paused)
		out.Paused = &paused
	}
	if e.Rating > 0 {
		rating := int(e.Rating)
		out.Rating = &rating
	}
	for _, c := range e.Copies {
		copy := LibraryCopy{
			Id:            c.ID,
			MediaType:     LibraryCopyMediaType(c.Media),
			Resolution:    optionalText((*LibraryCopyResolution)(c.Resolution)),
			Hdr:           optionalText((*LibraryCopyHdr)(c.HDR)),
			Audio:         optionalText((*LibraryCopyAudio)(c.Audio)),
			AudioChannels: optionalText((*LibraryCopyAudioChannels)(c.Channels)),
			Source:        LibraryCopySource(c.Source),
			LentTo:        c.LentTo,
			LentAt:        c.LentAt,
			AddedAt:       c.AddedAt,
		}
		if c.Is3D {
			copy.N3d = &c.Is3D
		}
		if c.Season != nil {
			season := int(*c.Season)
			copy.Season = &season
		}
		if c.Episode != nil {
			episode := int(*c.Episode)
			copy.Episode = &episode
		}
		out.Copies = append(out.Copies, copy)
	}
	if e.Item.Title.Kind == "show" {
		seasons := make([]OwnedSeason, 0, len(e.Seasons))
		for _, s := range e.Seasons {
			seasons = append(seasons, OwnedSeason{Number: int(s.Number), Whole: s.Whole, Have: int(s.Have), Of: int(s.Of)})
		}
		out.Seasons = &seasons
	}
	return out
}

func toLibraryPage(ctx context.Context, p core.LibraryPage, page, limit int) LibraryPage {
	out := LibraryPage{
		Items: make([]LibraryEntry, 0, len(p.Entries)), Total: p.Total, Uhd: p.UHD, Tape: p.Tape, Lent: p.Lent,
		UnwatchedMinutes: p.UnwatchedMinutes, Watched: p.Watched, NobodyMinutes: p.NobodyMinutes, Page: page, Limit: limit,
	}
	for _, e := range p.Entries {
		out.Items = append(out.Items, toLibraryEntry(ctx, e))
	}
	return out
}

func (s *Server) ListLibrary(ctx context.Context, req ListLibraryRequestObject) (ListLibraryResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return ListLibrary404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return ListLibrary401JSONResponse(notConnected), err
	}
	p := req.Params
	page, limit := 1, 50
	if p.Page != nil {
		page = *p.Page
	}
	if p.Limit != nil {
		limit = *p.Limit
	}
	result, err := core.Library(ctx, s.DB, c.ProfileID, core.LibraryQuery{
		Kind:    string(value(p.Type)),
		Media:   string(value(p.Format)),
		Genre:   value(p.Genre),
		TitleID: value(p.TitleId),
		Words:   value(p.Q),
		Letter:  value(p.Letter),
		Shelf:   string(value(p.Shelf)),
		Sort:    string(value(p.Sort)),
		Order:   string(value(p.Order)),
		Page:    page,
		Limit:   limit,
	})
	if errors.Is(err, core.ErrLibraryQuery) {
		return ListLibrary400JSONResponse{badLibraryQuery}, nil
	}
	if err != nil {
		return nil, err
	}
	return ListLibrary200JSONResponse(toLibraryPage(ctx, result, page, limit)), nil
}

func (s *Server) AddToLibrary(ctx context.Context, req AddToLibraryRequestObject) (AddToLibraryResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return AddToLibrary404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return AddToLibrary401JSONResponse(notConnected), err
	}
	copies := make([]core.NewCopy, 0, len(req.Body.Items))
	for _, i := range req.Body.Items {
		d := copyDetails(CopyDetails{
			MediaType:     CopyDetailsMediaType(i.MediaType),
			Resolution:    (*CopyDetailsResolution)(i.Resolution),
			Hdr:           (*CopyDetailsHdr)(i.Hdr),
			Audio:         (*CopyDetailsAudio)(i.Audio),
			AudioChannels: (*CopyDetailsAudioChannels)(i.AudioChannels),
			N3d:           i.N3d,
		})
		copies = append(copies, core.NewCopy{
			Ref: fromRef(i.Item), Media: d.Media, Resolution: d.Resolution, HDR: d.HDR, Audio: d.Audio, Channels: d.Channels, Is3D: d.Is3D,
		})
	}
	source := "hand"
	if _, bearer := ctx.Value(bearerKey).(string); bearer {
		source = "app"
	}
	result, err := core.AddToLibrary(ctx, s.DB, c.ProfileID, source, copies)
	switch {
	case errors.Is(err, core.ErrBadCopy):
		return AddToLibrary400JSONResponse{problem("invalid_copy", "That isn’t a format, resolution, HDR type, audio format or channel layout Tethr knows.")}, nil
	case errors.Is(err, core.ErrShelvesKids):
		return AddToLibrary403JSONResponse(shelvesKids), nil
	case err != nil:
		return nil, err
	}
	return AddToLibrary200JSONResponse(SyncResult{Added: total(result.Added), Existing: total(result.Existing), NotFound: toRefs(result.NotFound)}), nil
}

func (s *Server) LibraryShelves(ctx context.Context, req LibraryShelvesRequestObject) (LibraryShelvesResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return LibraryShelves404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return LibraryShelves401JSONResponse{notConnected}, err
	}
	size := 24
	if req.Params.Size != nil {
		size = min(max(*req.Params.Size, 1), 60)
	}
	shelves, err := core.Shelves(ctx, s.DB, c.ProfileID, size)
	if err != nil {
		return nil, err
	}
	out := make(LibraryShelves200JSONResponse, 0, len(shelves))
	for _, sh := range shelves {
		shelf := LibraryShelf{Shelf: LibraryShelfShelf(sh.Key), Page: toLibraryPage(ctx, sh.Page, 1, size)}
		if sh.Genre != "" {
			shelf.Genre = &sh.Genre
		}
		out = append(out, shelf)
	}
	return out, nil
}

func (s *Server) PickFromLibrary(ctx context.Context, req PickFromLibraryRequestObject) (PickFromLibraryResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return PickFromLibrary404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return PickFromLibrary401JSONResponse(notConnected), err
	}
	p := req.Params
	picked, err := core.PickFromLibrary(ctx, s.DB, c.ProfileID, core.LibraryQuery{
		Kind: string(value(p.Type)), Media: string(value(p.Format)), Genre: value(p.Genre),
	})
	if errors.Is(err, core.ErrLibraryQuery) {
		return PickFromLibrary400JSONResponse{badLibraryQuery}, nil
	}
	if err != nil {
		return nil, err
	}
	if picked == nil {
		return PickFromLibrary204Response{}, nil
	}
	return PickFromLibrary200JSONResponse(toLibraryEntry(ctx, *picked)), nil
}

func (s *Server) ChangeCopy(ctx context.Context, req ChangeCopyRequestObject) (ChangeCopyResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return ChangeCopy404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return ChangeCopy401JSONResponse(notConnected), err
	}
	switch err := core.ChangeCopy(ctx, s.DB, c.ProfileID, req.Id, copyDetails(*req.Body)); {
	case errors.Is(err, core.ErrBadCopy):
		return ChangeCopy400JSONResponse{problem("invalid_copy", "That isn’t a format, resolution, HDR type, audio format or channel layout Tethr knows.")}, nil
	case errors.Is(err, core.ErrShelvesKids):
		return ChangeCopy403JSONResponse(shelvesKids), nil
	case errors.Is(err, core.ErrNotFound):
		return ChangeCopy404JSONResponse(noSuchCopy), nil
	case errors.Is(err, core.ErrCopyExists):
		return ChangeCopy409JSONResponse(problem("copy_exists", "There’s already a copy of that in this format, so change or remove that one instead.")), nil
	case err != nil:
		return nil, err
	}
	return ChangeCopy204Response{}, nil
}

func (s *Server) RemoveCopy(ctx context.Context, req RemoveCopyRequestObject) (RemoveCopyResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return RemoveCopy404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return RemoveCopy401JSONResponse{notConnected}, err
	}
	switch err := core.RemoveCopy(ctx, s.DB, c.ProfileID, req.Id); {
	case errors.Is(err, core.ErrShelvesKids):
		return RemoveCopy403JSONResponse(shelvesKids), nil
	case errors.Is(err, core.ErrNotFound):
		return RemoveCopy404JSONResponse(noSuchCopy), nil
	case err != nil:
		return nil, err
	}
	return RemoveCopy204Response{}, nil
}

func (s *Server) LendCopy(ctx context.Context, req LendCopyRequestObject) (LendCopyResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return LendCopy404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return LendCopy401JSONResponse(notConnected), err
	}
	switch err := core.LendCopy(ctx, s.DB, c.ProfileID, req.Id, &req.Body.To); {
	case errors.Is(err, core.ErrLentTo):
		return LendCopy400JSONResponse{problem("invalid_name", "Say who has it, in up to 60 characters.")}, nil
	case errors.Is(err, core.ErrShelvesKids):
		return LendCopy403JSONResponse(shelvesKids), nil
	case errors.Is(err, core.ErrNotFound):
		return LendCopy404JSONResponse(noSuchCopy), nil
	case errors.Is(err, core.ErrCantLend):
		return LendCopy409JSONResponse(problem("cant_lend", "Only discs and tapes added by hand can be lent.")), nil
	case err != nil:
		return nil, err
	}
	return LendCopy204Response{}, nil
}

func (s *Server) ReturnCopy(ctx context.Context, req ReturnCopyRequestObject) (ReturnCopyResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return ReturnCopy404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return ReturnCopy401JSONResponse{notConnected}, err
	}
	switch err := core.LendCopy(ctx, s.DB, c.ProfileID, req.Id, nil); {
	case errors.Is(err, core.ErrShelvesKids):
		return ReturnCopy403JSONResponse(shelvesKids), nil
	case errors.Is(err, core.ErrNotFound):
		return ReturnCopy404JSONResponse(noSuchCopy), nil
	case err != nil:
		return nil, err
	}
	return ReturnCopy204Response{}, nil
}

func (s *Server) LibraryDetail(ctx context.Context, req LibraryDetailRequestObject) (LibraryDetailResponseObject, error) {
	c, ok, err := s.profileCaller(ctx, req.Params.ProfileId)
	if errors.Is(err, core.ErrNotFound) {
		return LibraryDetail404JSONResponse(noSuchProfile), nil
	}
	if !ok {
		return LibraryDetail401JSONResponse{notConnected}, err
	}
	d, err := core.LibraryDetails(ctx, s.DB, c.ProfileID, req.Id)
	if errors.Is(err, core.ErrNotFound) {
		return LibraryDetail404JSONResponse(problem("not_found", "There’s no film or show with that ID.")), nil
	}
	if err != nil {
		return nil, err
	}
	out := LibraryDetail{Household: make([]HouseholdWatch, 0, len(d.Household)), Watchlist: d.Watchlist, Lists: make([]ListName, 0, len(d.Lists)), LastWatchedAt: d.LastAt}
	if d.LastApp != "" {
		out.LastApp = &d.LastApp
	}
	for _, m := range d.Household {
		w := HouseholdWatch{ProfileId: m.ProfileID, Name: m.Name, Kind: HouseholdWatchKind(m.Kind), Plays: m.Plays, LastWatchedAt: m.LastAt, You: m.You}
		if m.Paused != nil {
			paused := float32(*m.Paused)
			w.Paused = &paused
		}
		if m.Rating > 0 {
			rating := int(m.Rating)
			w.Rating = &rating
		}
		out.Household = append(out.Household, w)
	}
	for _, l := range d.Lists {
		out.Lists = append(out.Lists, ListName{Id: l.ID, Name: l.Name})
	}
	if sp := d.Show; sp != nil {
		show := OwnedShowProgress{Aired: sp.Aired, Watched: sp.Watched, LatestSeason: int(sp.Latest)}
		if sp.Next != nil {
			show.Next = &EpisodeNumber{Season: int(sp.Next.Season), Number: int(sp.Next.Number)}
		}
		if sp.Coming != nil {
			show.Coming = &ComingSeason{Season: int(sp.Coming.Season)}
			if _, bearer := ctx.Value(bearerKey).(string); !bearer {
				show.Coming.FirstAired = &openapi_types.Date{Time: sp.Coming.At}
			}
		}
		out.Show = &show
	}
	return LibraryDetail200JSONResponse(out), nil
}
