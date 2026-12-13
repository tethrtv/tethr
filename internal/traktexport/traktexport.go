package traktexport

import (
	"archive/zip"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/tethrtv/tethr/internal/core"
)

var ErrNotAnExport = errors.New("that isn't a Trakt export zip")

type BadFileError struct {
	Name string
	Err  error
}

func (e BadFileError) Error() string { return e.Name + ": " + e.Err.Error() }
func (e BadFileError) Unwrap() error { return e.Err }

const maxUnpacked = 512 << 20

type ids struct {
	Trakt int64  `json:"trakt"`
	IMDB  string `json:"imdb"`
	TMDB  int64  `json:"tmdb"`
	TVDB  int64  `json:"tvdb"`
}

func (i ids) core() core.IDs {
	return core.IDs{Trakt: i.Trakt, IMDB: i.IMDB, TMDB: i.TMDB, TVDB: i.TVDB}
}

type media struct {
	Title string `json:"title"`
	Name  string `json:"name"`
	Year  *int   `json:"year"`
	IDs   ids    `json:"ids"`
}

func (m media) label() string {
	name := cmp.Or(m.Title, "Untitled")
	if m.Year != nil {
		return fmt.Sprintf("%s (%d)", name, *m.Year)
	}
	return name
}

type metadata struct {
	MediaType     string `json:"media_type"`
	Resolution    string `json:"resolution"`
	HDR           string `json:"hdr"`
	Audio         string `json:"audio"`
	AudioChannels string `json:"audio_channels"`
	ThreeD        bool   `json:"3d"`
}

func (m *metadata) copy() *core.CopyChanges {
	if m == nil {
		return nil
	}
	return &core.CopyChanges{Media: m.MediaType, Resolution: m.Resolution, HDR: m.HDR, Audio: m.Audio, Channels: m.AudioChannels, Is3D: m.ThreeD}
}

type entry struct {
	Type            string     `json:"type"`
	Action          string     `json:"action"`
	Rank            int        `json:"rank"`
	Notes           *string    `json:"notes"`
	Progress        float64    `json:"progress"`
	Rating          int16      `json:"rating"`
	WatchedAt       *time.Time `json:"watched_at"`
	ListedAt        *time.Time `json:"listed_at"`
	PausedAt        *time.Time `json:"paused_at"`
	RatedAt         *time.Time `json:"rated_at"`
	HiddenAt        *time.Time `json:"hidden_at"`
	CollectedAt     *time.Time `json:"collected_at"`
	LastCollectedAt *time.Time `json:"last_collected_at"`
	Metadata        *metadata  `json:"metadata"`
	Seasons         []struct {
		Number   int32 `json:"number"`
		Episodes []struct {
			Number      int32      `json:"number"`
			CollectedAt *time.Time `json:"collected_at"`
			Metadata    *metadata  `json:"metadata"`
		} `json:"episodes"`
	} `json:"seasons"`
	Movie  *media `json:"movie"`
	Show   *media `json:"show"`
	Person *media `json:"person"`
	Season *struct {
		Number int32 `json:"number"`
	} `json:"season"`
	Episode *struct {
		Season int32 `json:"season"`
		Number int32 `json:"number"`
		IDs    ids   `json:"ids"`
	} `json:"episode"`
}

func (e entry) item() core.ImportItem {
	var item core.ImportItem
	switch {
	case e.Movie != nil:
		item.Ref = core.Ref{Kind: "movie", IDs: e.Movie.IDs.core()}
		item.Label = e.Movie.label()
	case e.Show == nil:
		item.Ref = core.Ref{Kind: e.Type}
		item.Label = "Something with no title"
		if e.Person != nil && e.Person.Name != "" {
			item.Label = e.Person.Name
		}
	case e.Episode != nil:
		item.Ref = core.Ref{Kind: "episode", IDs: core.IDs{TMDB: e.Episode.IDs.TMDB}, Show: e.Show.IDs.core(), Season: &e.Episode.Season, Number: &e.Episode.Number}
		item.Label = fmt.Sprintf("%s %dx%02d", e.Show.label(), e.Episode.Season, e.Episode.Number)
	case e.Season != nil:
		item.Ref = core.Ref{Kind: "season", Show: e.Show.IDs.core(), Season: &e.Season.Number}
		item.Label = fmt.Sprintf("%s season %d", e.Show.label(), e.Season.Number)
	default:
		item.Ref = core.Ref{Kind: "show", IDs: e.Show.IDs.core()}
		item.Label = e.Show.label()
	}
	return item
}

var (
	files     = regexp.MustCompile(`^(watched-history|lists-watchlist|watched-playback|ratings-(?:movies|shows|seasons|episodes)|collection-(?:movies|shows)|hidden-[a-z-]+)(?:-\d+)?\.json$`)
	listIndex = regexp.MustCompile(`^lists-lists(?:-\d+)?\.json$`)
)

type list struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Privacy     string  `json:"privacy"`
	SortBy      string  `json:"sort_by"`
	SortHow     string  `json:"sort_how"`
	ItemCount   int     `json:"item_count"`
	IDs         struct {
		Trakt int64  `json:"trakt"`
		Slug  string `json:"slug"`
	} `json:"ids"`
}

func Read(r io.ReaderAt, size int64) (core.ImportFile, error) {
	var out core.ImportFile
	z, err := zip.NewReader(r, size)
	if err != nil {
		return out, ErrNotAnExport
	}
	rd := &reader{budget: maxUnpacked, rows: core.MaxImportRows}
	found := false
	for _, f := range z.File {
		m := files.FindStringSubmatch(path.Base(f.Name))
		if m == nil || f.FileInfo().IsDir() {
			continue
		}
		found = true
		entries, err := readJSON[entry](f, rd)
		if err != nil {
			return out, badFile(f, err)
		}
		kind := m[1]
		if kind == "lists-watchlist" {
			slices.SortStableFunc(entries, func(a, b entry) int { return cmp.Compare(a.Rank, b.Rank) })
		}
		for _, e := range entries {
			item := e.item()
			switch {
			case kind == "watched-history":
				item.At, item.Action = e.WatchedAt, e.Action
				out.History = append(out.History, item)
			case kind == "lists-watchlist":
				item.At, item.Notes = e.ListedAt, strings.TrimSpace(deref(e.Notes))
				out.Watchlist = append(out.Watchlist, item)
			case kind == "watched-playback":
				item.At, item.Progress = e.PausedAt, e.Progress
				out.Playback = append(out.Playback, item)
			case strings.HasPrefix(kind, "ratings-"):
				item.At, item.Rating = e.RatedAt, e.Rating
				out.Ratings = append(out.Ratings, item)
			case kind == "collection-movies":
				item.At, item.Copy = e.CollectedAt, e.Metadata.copy()
				out.Collection = append(out.Collection, item)
			case kind == "collection-shows":
				before := len(out.Collection)
				for _, season := range e.Seasons {
					if e.Show == nil {
						break
					}
					for _, ep := range season.Episodes {
						out.Collection = append(out.Collection, core.ImportItem{
							Ref:   core.Ref{Kind: "episode", Show: e.Show.IDs.core(), Season: &season.Number, Number: &ep.Number},
							Label: fmt.Sprintf("%s %dx%02d", e.Show.label(), season.Number, ep.Number),
							At:    cmp.Or(ep.CollectedAt, e.LastCollectedAt),
							Copy:  ep.Metadata.copy(),
						})
					}
				}
				if len(out.Collection) == before {
					out.Collection = append(out.Collection, item)
				}
			default:
				item.At = e.HiddenAt
				item.Section = strings.ReplaceAll(strings.TrimPrefix(kind, "hidden-"), "-", "_")
				out.Hidden = append(out.Hidden, item)
			}
		}
	}
	lists, err := readLists(z, rd)
	if err != nil {
		return out, err
	}
	if !found && lists == nil {
		return out, ErrNotAnExport
	}
	out.Lists = lists
	return out, nil
}

func readLists(z *zip.Reader, r *reader) ([]core.ImportList, error) {
	var index []list
	for _, f := range z.File {
		if !listIndex.MatchString(path.Base(f.Name)) || f.FileInfo().IsDir() {
			continue
		}
		page, err := readJSON[list](f, r)
		if err != nil {
			return nil, badFile(f, err)
		}
		index = append(index, page...)
	}
	if index == nil {
		return nil, nil
	}
	out := make([]core.ImportList, 0, len(index))
	for _, l := range index {
		prefix := fmt.Sprintf("lists-list-%d-", l.IDs.Trakt)
		var pages []*zip.File
		for _, f := range z.File {
			name := path.Base(f.Name)
			if strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".json") && !f.FileInfo().IsDir() {
				pages = append(pages, f)
			}
		}
		slices.SortFunc(pages, func(a, b *zip.File) int { return cmp.Compare(path.Base(a.Name), path.Base(b.Name)) })
		var entries []entry
		for _, f := range pages {
			got, err := readJSON[entry](f, r)
			if err != nil {
				return nil, badFile(f, err)
			}
			entries = append(entries, got...)
		}
		slices.SortStableFunc(entries, func(a, b entry) int { return cmp.Compare(a.Rank, b.Rank) })
		il := core.ImportList{Name: l.Name, Description: deref(l.Description), Privacy: l.Privacy, SortBy: l.SortBy, SortHow: l.SortHow}
		for _, e := range entries {
			item := e.item()
			item.At, item.Notes = e.ListedAt, strings.TrimSpace(deref(e.Notes))
			il.Items = append(il.Items, item)
		}
		if len(pages) == 0 && l.ItemCount > 0 {
			if l.ItemCount > r.rows {
				return nil, core.ErrTooManyRows
			}
			r.rows -= l.ItemCount
			il.Items = append(il.Items, core.ImportItem{Label: cmp.Or(l.Name, "A list") + ": its items are missing from the export"})
			il.Items = append(il.Items, make([]core.ImportItem, l.ItemCount-1)...)
		}
		out = append(out, il)
	}
	return out, nil
}

type reader struct {
	budget int64
	rows   int
}

func badFile(f *zip.File, err error) error {
	if errors.Is(err, core.ErrTooManyRows) || errors.Is(err, core.ErrTooBig) {
		return err
	}
	return BadFileError{Name: path.Base(f.Name), Err: err}
}

func readJSON[T any](f *zip.File, r *reader) ([]T, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	limited := &io.LimitedReader{R: rc, N: r.budget + 1}
	defer func() { r.budget = limited.N - 1 }()
	d := json.NewDecoder(limited)
	tok, err := d.Token()
	if err != nil {
		return nil, tooBig(limited, err)
	}
	if tok == nil {
		return nil, nil
	}
	if tok != json.Delim('[') {
		return nil, errors.New("expected a list")
	}
	var entries []T
	for d.More() {
		if r.rows == 0 {
			return nil, core.ErrTooManyRows
		}
		var v T
		if err := d.Decode(&v); err != nil {
			return nil, tooBig(limited, err)
		}
		r.rows--
		entries = append(entries, v)
	}
	_, err = d.Token()
	return entries, tooBig(limited, err)
}

func tooBig(limited *io.LimitedReader, err error) error {
	if limited.N <= 0 {
		return core.ErrTooBig
	}
	return err
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
