package core

import (
	"context"
	"errors"
	"maps"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tethrtv/tethr/internal/store"
)

var (
	ErrBadCopy      = errors.New("that isn't a format, resolution, HDR type, audio format or channel layout Tethr knows")
	ErrCopyExists   = errors.New("there's already a copy like that")
	ErrCantLend     = errors.New("only discs and tapes added by hand can be lent")
	ErrLentTo       = errors.New("say who it's lent to in up to 60 characters")
	ErrLibraryQuery = errors.New("that isn't a type, format, shelf, sort, letter, search or page size the library understands")
	ErrShelvesKids  = errors.New("kids and guest profiles can see the library but not change it")
)

var (
	MediaTypes     = []string{"digital", "bluray", "hddvd", "dvd", "vcd", "vhs", "betamax", "laserdisc"}
	Resolutions    = []string{"uhd_4k", "hd_1080p", "hd_1080i", "hd_720p", "sd_480p", "sd_480i", "sd_576p", "sd_576i"}
	HDRTypes       = []string{"dolby_vision", "hdr10", "hdr10_plus", "hlg"}
	AudioFormats   = []string{"lpcm", "mp3", "mp2", "aac", "ogg", "ogg_opus", "wma", "flac", "dts", "dts_ma", "dts_hr", "dts_x", "auro_3d", "dolby_digital", "dolby_digital_plus", "dolby_digital_plus_atmos", "dolby_atmos", "dolby_truehd", "dolby_prologic"}
	AudioChannels  = []string{"1.0", "2.0", "2.1", "3.0", "3.1", "4.0", "4.1", "5.0", "5.1", "5.1.2", "5.1.4", "6.1", "7.1", "7.1.2", "7.1.4", "9.1", "10.1"}
	LibraryShelves = []string{"new", "rewind", "watchlist", "new_season", "unfinished", "picks", "rewatch", "unwatched", "nobody", "twice", "lent"}
)

type NewCopy struct {
	Ref        Ref
	Media      string
	Resolution string
	HDR        string
	Audio      string
	Channels   string
	Is3D       bool
}

type CopyChanges struct {
	Media      string
	Resolution string
	HDR        string
	Audio      string
	Channels   string
	Is3D       bool
}

type Copy struct {
	ID         int64
	Media      string
	Resolution *string
	HDR        *string
	Audio      *string
	Channels   *string
	Is3D       bool
	Source     string
	Season     *int32
	Episode    *int32
	LentTo     *string
	LentAt     *time.Time
	AddedAt    time.Time
	UpdatedAt  time.Time
}

type OwnedSeason struct {
	Number int32
	Whole  bool
	Have   int32
	Of     int32
}

type LibraryEntry struct {
	Item    Item
	Genres  []string
	AddedAt time.Time
	Plays   int64
	Paused  *float64
	Rating  int16
	Copies  []Copy
	Seasons []OwnedSeason
}

type LibraryQuery struct {
	TitleID int64
	Kind    string
	Media   string
	Genre   string
	Words   string
	Letter  string
	Shelf   string
	Sort    string
	Order   string
	Page    int
	Limit   int
}

type LibraryPage struct {
	Entries          []LibraryEntry
	Total            int
	UHD              int
	Tape             int
	Lent             int
	UnwatchedMinutes int
	Watched          int
	NobodyMinutes    int
}

type Shelf struct {
	Key   string
	Genre string
	Page  LibraryPage
}

func checkCopy(c CopyChanges) error {
	ok := func(v string, allowed []string) bool { return v == "" || slices.Contains(allowed, v) }
	if c.Media == "" || !ok(c.Media, MediaTypes) || !ok(c.Resolution, Resolutions) || !ok(c.HDR, HDRTypes) ||
		!ok(c.Audio, AudioFormats) || !ok(c.Channels, AudioChannels) {
		return ErrBadCopy
	}
	return nil
}

func householdOf(ctx context.Context, q *store.Queries, profileID int64) (int64, error) {
	p, err := q.ProfileByID(ctx, profileID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	return p.HouseholdID, err
}

func libraryEditor(ctx context.Context, q *store.Queries, profileID int64) (int64, error) {
	p, err := q.ProfileByID(ctx, profileID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if p.Kind == "kids" || p.Kind == "guest" {
		return 0, ErrShelvesKids
	}
	return p.HouseholdID, nil
}

func AddToLibrary(ctx context.Context, db *pgxpool.Pool, profileID int64, source string, copies []NewCopy) (SyncResult, error) {
	var result SyncResult
	for _, c := range copies {
		if err := checkCopy(CopyChanges{Media: c.Media, Resolution: c.Resolution, HDR: c.HDR, Audio: c.Audio, Channels: c.Channels}); err != nil {
			return result, err
		}
	}
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		q := store.New(tx)
		household, err := libraryEditor(ctx, q, profileID)
		if err != nil {
			return err
		}
		for _, c := range copies {
			r, err := resolve(ctx, q, c.Ref, true)
			if errors.Is(err, ErrNotFound) {
				result.NotFound = append(result.NotFound, c.Ref)
				continue
			}
			if err != nil {
				return err
			}
			rows, err := q.AddLibraryCopy(ctx, store.AddLibraryCopyParams{
				HouseholdID:   household,
				TitleID:       r.title.ID,
				SeasonID:      r.seasonID(),
				EpisodeID:     r.episodeID(),
				MediaType:     c.Media,
				Resolution:    optional(c.Resolution),
				Hdr:           optional(c.HDR),
				Audio:         optional(c.Audio),
				AudioChannels: optional(c.Channels),
				Is3d:          c.Is3D,
				Source:        source,
				AddedBy:       &profileID,
			})
			if err != nil {
				return err
			}
			if len(rows) == 1 && rows[0] {
				result.Added.add(c.Ref.Kind)
			} else {
				result.Existing.add(c.Ref.Kind)
			}
		}
		return markCollected(ctx, q, profileID)
	})
	return result, err
}

func ChangeCopy(ctx context.Context, db *pgxpool.Pool, profileID, id int64, c CopyChanges) error {
	if err := checkCopy(c); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		q := store.New(tx)
		household, err := libraryEditor(ctx, q, profileID)
		if err != nil {
			return err
		}
		n, err := q.ChangeLibraryCopy(ctx, store.ChangeLibraryCopyParams{
			ID:            id,
			HouseholdID:   household,
			MediaType:     c.Media,
			Resolution:    optional(c.Resolution),
			Hdr:           optional(c.HDR),
			Audio:         optional(c.Audio),
			AudioChannels: optional(c.Channels),
			Is3d:          c.Is3D,
		})
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrCopyExists
		}
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		return markCollected(ctx, q, profileID)
	})
}

func LendCopy(ctx context.Context, db *pgxpool.Pool, profileID, id int64, to *string) error {
	if to != nil {
		name := strings.Join(strings.Fields(*to), " ")
		if name == "" || utf8.RuneCountInString(name) > 60 {
			return ErrLentTo
		}
		to = &name
	}
	q := store.New(db)
	household, err := libraryEditor(ctx, q, profileID)
	if err != nil {
		return err
	}
	c, err := q.LibraryCopy(ctx, store.LibraryCopyParams{ID: id, HouseholdID: household})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if to != nil && (c.Source != "hand" || c.MediaType == "digital") {
		return ErrCantLend
	}
	n, err := q.LendLibraryCopy(ctx, store.LendLibraryCopyParams{ID: id, HouseholdID: household, LentTo: to})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrCantLend
	}
	return nil
}

func RemoveCopy(ctx context.Context, db *pgxpool.Pool, profileID, id int64) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		q := store.New(tx)
		household, err := libraryEditor(ctx, q, profileID)
		if err != nil {
			return err
		}
		n, err := q.RemoveLibraryCopy(ctx, store.RemoveLibraryCopyParams{ID: id, HouseholdID: household})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		return markCollected(ctx, q, profileID)
	})
}

func Library(ctx context.Context, db *pgxpool.Pool, viewer int64, query LibraryQuery) (LibraryPage, error) {
	return library(ctx, store.New(db), viewer, query)
}

func library(ctx context.Context, q *store.Queries, viewer int64, query LibraryQuery) (LibraryPage, error) {
	var page LibraryPage
	letter := strings.ToUpper(query.Letter)
	known := func(v string, allowed ...string) bool { return v == "" || slices.Contains(allowed, v) }
	if (letter != "" && (len(letter) != 1 || !strings.Contains("ABCDEFGHIJKLMNOPQRSTUVWXYZ#", letter))) ||
		utf8.RuneCountInString(query.Words) > 100 || query.Limit < 0 || query.Limit > 100 ||
		!known(query.Kind, "movie", "show") || !known(query.Shelf, LibraryShelves...) ||
		!known(query.Sort, "added", "title", "year", "runtime", "plays", "rating", "random") || !known(query.Order, "asc", "desc") || !known(query.Media, append([]string{"uhd"}, MediaTypes...)...) {
		return page, ErrLibraryQuery
	}
	household, err := householdOf(ctx, q, viewer)
	if err != nil {
		return page, err
	}
	kids, err := isKids(ctx, q, viewer)
	if err != nil {
		return page, err
	}
	limit := query.Limit
	if limit == 0 {
		limit = 100
	}
	skip := 0
	if query.Page > 1 {
		skip = (query.Page - 1) * limit
	}
	params := store.LibraryTitlesParams{
		HouseholdID: household,
		Viewer:      viewer,
		ForKids:     kids,
		TitleID:     optionalID(query.TitleID),
		Kind:        optional(query.Kind),
		Media:       optional(query.Media),
		Genre:       optional(query.Genre),
		Words:       optional(strings.TrimSpace(query.Words)),
		Letter:      optional(letter),
		Sort:        query.Sort,
		Descending:  query.Order == "desc" || (query.Order == "" && query.Sort != "title"),
		PageSize:    int32(limit),
		Skip:        int32(skip),
	}
	switch query.Shelf {
	case "new":
		since := time.Now().AddDate(0, 0, -30)
		params.AddedSince = &since
	case "rewind":
		params.PausedOnly = true
	case "picks":
		params.MinRating = ptrTo(int16(9))
		if params.Sort == "" {
			params.Sort = "rating"
		}
	case "unwatched":
		params.UnwatchedOnly = true
	case "lent":
		params.LentOnly = true
	case "watchlist", "new_season", "unfinished", "rewatch", "nobody", "twice":
		params.Shelf = &query.Shelf
	}
	rows, err := q.LibraryTitles(ctx, params)
	if err != nil {
		return page, err
	}
	if len(rows) == 0 && skip > 0 {
		params.Skip, params.PageSize = 0, 1
		if rows, err = q.LibraryTitles(ctx, params); err != nil {
			return page, err
		}
		if len(rows) == 1 {
			page.totals(rows[0])
		}
		return page, nil
	}
	if len(rows) == 0 {
		return page, nil
	}
	first := rows[0]
	page.totals(first)

	page.Entries, err = entries(ctx, q, viewer, household, rows)
	return page, err
}

func wholeLibrary(ctx context.Context, q *store.Queries, viewer int64) ([]LibraryEntry, error) {
	household, err := householdOf(ctx, q, viewer)
	if err != nil {
		return nil, err
	}
	kids, err := isKids(ctx, q, viewer)
	if err != nil {
		return nil, err
	}
	rows, err := q.LibraryTitles(ctx, store.LibraryTitlesParams{
		HouseholdID: household, Viewer: viewer, ForKids: kids, Sort: "title", PageSize: math.MaxInt32,
	})
	if err != nil {
		return nil, err
	}
	return entries(ctx, q, viewer, household, rows)
}

func entries(ctx context.Context, q *store.Queries, viewer, household int64, rows []store.LibraryTitlesRow) ([]LibraryEntry, error) {
	ids := make([]int64, 0, len(rows))
	var shows []int64
	for _, r := range rows {
		ids = append(ids, r.ID)
		if r.Kind == "show" {
			shows = append(shows, r.ID)
		}
	}
	c, err := loadCatalogue(ctx, q, viewer, ids, nil)
	if err != nil {
		return nil, err
	}
	copies, err := q.LibraryCopiesOf(ctx, store.LibraryCopiesOfParams{HouseholdID: household, TitleIds: ids})
	if err != nil {
		return nil, err
	}
	sizes, err := q.SeasonSizes(ctx, shows)
	if err != nil {
		return nil, err
	}
	byTitle := map[int64][]store.LibraryCopiesOfRow{}
	for _, cp := range copies {
		byTitle[cp.TitleID] = append(byTitle[cp.TitleID], cp)
	}
	sizesOf := map[int64][]store.SeasonSizesRow{}
	for _, s := range sizes {
		sizesOf[s.ShowID] = append(sizesOf[s.ShowID], s)
	}
	out := make([]LibraryEntry, 0, len(rows))
	for _, r := range rows {
		e := LibraryEntry{Item: c.item(r.ID, nil, nil), Genres: r.Genres, AddedAt: r.AddedAt, Plays: r.Plays, Rating: r.Rating}
		if r.Paused {
			progress := r.Progress
			e.Paused = &progress
		}
		for _, cp := range byTitle[r.ID] {
			e.Copies = append(e.Copies, Copy{
				ID: cp.ID, Media: cp.MediaType, Resolution: cp.Resolution, HDR: cp.Hdr, Audio: cp.Audio, Channels: cp.AudioChannels,
				Is3D: cp.Is3d, Source: cp.Source, Season: cp.WholeSeason, Episode: cp.EpisodeNumber,
				LentTo: cp.LentTo, LentAt: cp.LentAt, AddedAt: cp.AddedAt, UpdatedAt: cp.UpdatedAt,
			})
			if cp.EpisodeSeason != nil {
				e.Copies[len(e.Copies)-1].Season = cp.EpisodeSeason
			}
		}
		if r.Kind == "show" {
			e.Seasons = ownedSeasons(byTitle[r.ID], sizesOf[r.ID])
		}
		out = append(out, e)
	}
	return out, nil
}

func (p *LibraryPage) totals(r store.LibraryTitlesRow) {
	p.Total, p.UHD, p.Tape, p.Lent = int(r.Total), int(r.TotalUhd), int(r.TotalTape), int(r.TotalLent)
	p.UnwatchedMinutes, p.Watched, p.NobodyMinutes = int(r.UnwatchedMinutes), int(r.TotalWatched), int(r.NobodyMinutes)
}

func ownedSeasons(copies []store.LibraryCopiesOfRow, sizes []store.SeasonSizesRow) []OwnedSeason {
	whole := map[int32]bool{}
	episodes := map[int32]map[int32]bool{}
	everything := false
	for _, c := range copies {
		switch {
		case c.WholeSeason != nil:
			whole[*c.WholeSeason] = true
		case c.EpisodeSeason != nil && c.EpisodeNumber != nil:
			if episodes[*c.EpisodeSeason] == nil {
				episodes[*c.EpisodeSeason] = map[int32]bool{}
			}
			episodes[*c.EpisodeSeason][*c.EpisodeNumber] = true
		case c.SeasonID == nil && c.EpisodeID == nil:
			everything = true
		}
	}
	of := map[int32]int32{}
	var numbers []int32
	for _, s := range sizes {
		of[s.SeasonNumber] = s.Episodes
		numbers = append(numbers, s.SeasonNumber)
	}
	for n := range whole {
		if _, ok := of[n]; !ok {
			numbers = append(numbers, n)
		}
	}
	for n := range episodes {
		if _, ok := of[n]; !ok && !whole[n] {
			numbers = append(numbers, n)
		}
	}
	slices.Sort(numbers)
	numbers = slices.Compact(numbers)
	seasons := make([]OwnedSeason, 0, len(numbers))
	for _, n := range numbers {
		s := OwnedSeason{Number: n, Whole: everything || whole[n], Of: of[n], Have: int32(len(episodes[n]))}
		if s.Whole {
			s.Have = s.Of
		}
		seasons = append(seasons, s)
	}
	return seasons
}

var shelfRules = map[string]func(r store.LibraryTitlesRow, since time.Time) bool{
	"new":        func(r store.LibraryTitlesRow, since time.Time) bool { return !r.AddedAt.Before(since) },
	"rewind":     func(r store.LibraryTitlesRow, _ time.Time) bool { return r.Paused },
	"watchlist":  func(r store.LibraryTitlesRow, _ time.Time) bool { return r.OnWatchlist },
	"new_season": func(r store.LibraryTitlesRow, _ time.Time) bool { return r.NewSeason },
	"unfinished": func(r store.LibraryTitlesRow, _ time.Time) bool { return r.Unfinished },
	"picks":      func(r store.LibraryTitlesRow, _ time.Time) bool { return r.Rating >= 9 },
	"rewatch":    func(r store.LibraryTitlesRow, _ time.Time) bool { return r.DueRewatch },
	"unwatched":  func(r store.LibraryTitlesRow, _ time.Time) bool { return r.Plays == 0 && !r.Paused },
	"nobody":     func(r store.LibraryTitlesRow, _ time.Time) bool { return !r.HouseholdPlayed },
	"twice":      func(r store.LibraryTitlesRow, _ time.Time) bool { return r.Twice },
	"lent":       func(r store.LibraryTitlesRow, _ time.Time) bool { return r.Lent },
}

func Shelves(ctx context.Context, db *pgxpool.Pool, viewer int64, size int) ([]Shelf, error) {
	q := store.New(db)
	household, err := householdOf(ctx, q, viewer)
	if err != nil {
		return nil, err
	}
	kids, err := isKids(ctx, q, viewer)
	if err != nil {
		return nil, err
	}
	rows, err := q.LibraryTitles(ctx, store.LibraryTitlesParams{
		HouseholdID: household, Viewer: viewer, ForKids: kids, Descending: true, PageSize: math.MaxInt32,
	})
	if err != nil {
		return nil, err
	}
	since := time.Now().AddDate(0, 0, -30)
	type shelf struct {
		key, genre string
		rows       []store.LibraryTitlesRow
	}
	var found []shelf
	for _, key := range LibraryShelves {
		var matched []store.LibraryTitlesRow
		for _, r := range rows {
			if shelfRules[key](r, since) {
				matched = append(matched, r)
			}
		}
		if key == "picks" {
			slices.SortStableFunc(matched, func(a, b store.LibraryTitlesRow) int { return int(b.Rating) - int(a.Rating) })
		}
		if len(matched) > 0 {
			found = append(found, shelf{key: key, rows: matched})
		}
	}
	counts := map[string]int{}
	for _, r := range rows {
		for _, g := range r.Genres {
			counts[g]++
		}
	}
	genres := slices.Collect(maps.Keys(counts))
	slices.SortFunc(genres, func(a, b string) int {
		if counts[a] != counts[b] {
			return counts[b] - counts[a]
		}
		return strings.Compare(a, b)
	})
	for _, g := range genres[:min(6, len(genres))] {
		var matched []store.LibraryTitlesRow
		for _, r := range rows {
			if slices.Contains(r.Genres, g) {
				matched = append(matched, r)
			}
		}
		found = append(found, shelf{key: "genre", genre: g, rows: matched})
	}

	var shown []store.LibraryTitlesRow
	seen := map[int64]bool{}
	for _, f := range found {
		for _, r := range f.rows[:min(size, len(f.rows))] {
			if !seen[r.ID] {
				seen[r.ID] = true
				shown = append(shown, r)
			}
		}
	}
	all, err := entries(ctx, q, viewer, household, shown)
	if err != nil {
		return nil, err
	}
	byID := map[int64]LibraryEntry{}
	for _, e := range all {
		byID[e.Item.Title.ID] = e
	}
	shelves := make([]Shelf, 0, len(found))
	for _, f := range found {
		page := LibraryPage{Total: len(f.rows)}
		for i, r := range f.rows {
			if i < size {
				page.Entries = append(page.Entries, byID[r.ID])
			}
			if r.Uhd {
				page.UHD++
			}
			if r.Tape {
				page.Tape++
			}
			if r.Lent {
				page.Lent++
			}
			if r.Plays > 0 {
				page.Watched++
			} else {
				page.UnwatchedMinutes += int(r.Minutes)
			}
			if !r.HouseholdPlayed {
				page.NobodyMinutes += int(r.Minutes)
			}
		}
		shelves = append(shelves, Shelf{Key: f.key, Genre: f.genre, Page: page})
	}
	return shelves, nil
}

func PickFromLibrary(ctx context.Context, db *pgxpool.Pool, viewer int64, query LibraryQuery) (*LibraryEntry, error) {
	query.Shelf, query.Sort, query.Limit, query.Page = "unwatched", "random", 1, 1
	page, err := Library(ctx, db, viewer, query)
	if err != nil || len(page.Entries) == 0 {
		return nil, err
	}
	return &page.Entries[0], nil
}

func ptrTo[T any](v T) *T { return &v }

func optionalID(id int64) *int64 {
	if id == 0 {
		return nil
	}
	return &id
}

type HouseholdWatch struct {
	ProfileID int64
	Name      string
	Kind      string
	Plays     int64
	LastAt    *time.Time
	Paused    *float64
	Rating    int16
	You       bool
}

type EpisodeNumber struct {
	Season int32
	Number int32
}

type ComingSeason struct {
	Season int32
	At     time.Time
}

type OwnedShowProgress struct {
	Aired   int
	Watched int
	Next    *EpisodeNumber
	Latest  int32
	Coming  *ComingSeason
}

type ListName struct {
	ID   int64
	Name string
}

type LibraryDetail struct {
	Household  []HouseholdWatch
	LastAt     *time.Time
	LastApp    string
	LastAction string
	Show       *OwnedShowProgress
	Watchlist  bool
	Lists      []ListName
}

func LibraryDetails(ctx context.Context, db *pgxpool.Pool, viewer, titleID int64) (LibraryDetail, error) {
	var d LibraryDetail
	q := store.New(db)
	me, err := q.ProfileByID(ctx, viewer)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, ErrNotFound
	}
	if err != nil {
		return d, err
	}
	found, err := q.CatalogueTitles(ctx, []int64{titleID})
	if err != nil {
		return d, err
	}
	if len(found) == 0 {
		return d, ErrNotFound
	}
	t := found[0]
	members, err := q.HouseholdTitlePlays(ctx, store.HouseholdTitlePlaysParams{TitleID: t.ID, HouseholdID: me.HouseholdID})
	if err != nil {
		return d, err
	}
	alone := me.Kind == "kids" || me.Kind == "guest"
	for _, m := range members {
		if alone && m.ID != viewer {
			continue
		}
		w := HouseholdWatch{ProfileID: m.ID, Name: m.Name, Kind: m.Kind, Plays: m.Plays, You: m.ID == viewer}
		if m.Seen {
			at := m.LastAt
			w.LastAt = &at
		}
		if m.Paused {
			progress := m.Progress
			w.Paused = &progress
		}
		if m.Rating != nil {
			w.Rating = *m.Rating
		}
		d.Household = append(d.Household, w)
	}

	last, err := q.LastTitlePlay(ctx, store.LastTitlePlayParams{ProfileID: viewer, TitleID: t.ID})
	switch {
	case err == nil:
		d.LastAt, d.LastAction = &last.WatchedAt, last.Action
		if last.App != nil {
			d.LastApp = *last.App
		}
	case !errors.Is(err, pgx.ErrNoRows):
		return d, err
	}

	lists, err := q.TitleListNames(ctx, store.TitleListNamesParams{ProfileID: viewer, TitleID: t.ID})
	if err != nil {
		return d, err
	}
	for _, l := range lists {
		if l.Kind == "watchlist" {
			d.Watchlist = true
			continue
		}
		d.Lists = append(d.Lists, ListName{ID: l.ID, Name: l.Name})
	}

	if t.Kind != "show" {
		return d, nil
	}
	episodes, err := q.ShowEpisodesAired(ctx, t.ID)
	if err != nil {
		return d, err
	}
	seen, err := q.WatchedEpisodesOf(ctx, store.WatchedEpisodesOfParams{ProfileID: viewer, TitleID: t.ID})
	if err != nil {
		return d, err
	}
	watched := map[int64]bool{}
	for _, id := range seen {
		watched[id] = true
	}
	today := time.Now()
	s := OwnedShowProgress{}
	lastSeen := -1
	var aired []store.ShowEpisodesAiredRow
	for _, e := range episodes {
		if e.FirstAired == nil || e.FirstAired.After(today) {
			if e.FirstAired != nil && e.SeasonNumber > s.Latest && s.Coming == nil {
				s.Coming = &ComingSeason{Season: e.SeasonNumber, At: *e.FirstAired}
			}
			continue
		}
		aired = append(aired, e)
		s.Latest = max(s.Latest, e.SeasonNumber)
		if watched[e.ID] {
			s.Watched++
			lastSeen = len(aired) - 1
		}
	}
	if s.Coming != nil && s.Coming.Season <= s.Latest {
		s.Coming = nil
	}
	s.Aired = len(aired)
	for _, e := range aired[lastSeen+1:] {
		if !watched[e.ID] {
			s.Next = &EpisodeNumber{Season: e.SeasonNumber, Number: e.EpisodeNumber}
			break
		}
	}
	d.Show = &s
	return d, nil
}
