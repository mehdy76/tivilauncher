package seerr

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Kinds of titles.
const (
	Movie  = "movie"
	Series = "tv"
)

// Availability of a title or a season.
const (
	None       = "none"
	Pending    = "pending" // waits for somebody to approve it
	Processing = "processing"
	Partial    = "partial"
	Available  = "available"
	Blocked    = "blocked"
)

// Title is a film or a series.
type Title struct {
	Kind         string `json:"kind"`
	ID           int    `json:"id"` // of TMDB: a film and a series may share one
	Title        string `json:"title"`
	Year         int    `json:"year"`   // 0 when unknown
	Poster       string `json:"poster"` // empty when there is none
	Availability string `json:"availability"`
}

func (t Title) valid() bool {
	return (t.Kind == Movie || t.Kind == Series) && t.ID > 0 && t.Title != ""
}

// Page is a part of a list. The first one is 1.
type Page struct {
	Items []Title `json:"items"`
	Page  int     `json:"page"`
	Pages int     `json:"pages"`
}

// Season is one of a series.
type Season struct {
	Number         int    `json:"number"`
	Name           string `json:"name"`
	Episodes       int    `json:"episodes"`
	Availability   string `json:"availability"`
	Availability4K string `json:"availability4k"`
}

// Detail is all that is shown of a title.
type Detail struct {
	Title
	Availability4K string    `json:"availability4k"` // the server follows this version on its own
	Overview       string    `json:"overview"`
	Backdrop       string    `json:"backdrop"`
	Minutes        int       `json:"minutes"`
	Genres         []string  `json:"genres"`
	Rating         float64   `json:"rating"` // out of 10
	Seasons        []Season  `json:"seasons"`
	Requests       []Request `json:"requests"` // not finished, the latest first
	About          About     `json:"about"`
}

// About is what helps to choose a title. Dates are such as 2026-12-27, or empty.
type About struct {
	Released string   `json:"released"` // in the cinemas of the user, or its first episode
	Digital  string   `json:"digital"`  // of a film, when it can be bought online
	Next     string   `json:"next"`     // the next episode
	State    string   `json:"state"`    // of a series: running, ended, canceled, or empty
	Votes    int      `json:"votes"`    // behind the rating
	Tagline  string   `json:"tagline"`
	By       []string `json:"by"` // who directed the film, or created the series
	Cast     []Person `json:"cast"`
}

// Person plays in a title.
type Person struct {
	Name  string `json:"name"`
	Role  string `json:"role"`
	Photo string `json:"photo"` // empty when there is none
}

// Ratings are those of other sites, 0 when unknown.
type Ratings struct {
	Critics  int     `json:"critics"`  // out of 100, on Rotten Tomatoes
	Audience int     `json:"audience"` // the same
	IMDb     float64 `json:"imdb"`     // out of 10
}

// Request is what somebody asked for.
type Request struct {
	ID          int     `json:"id"`
	Title       Title   `json:"title"` // without a name when the server cannot tell it
	State       string  `json:"state"`
	Seasons     []int   `json:"seasons"`
	By          string  `json:"by"`
	Created     string  `json:"created"`
	Progress    float64 `json:"progress"` // -1 when nothing is being downloaded
	FourK       bool    `json:"fourK"`
	Cancellable bool    `json:"cancellable"`
}

// Quality is a quality profile of Radarr or Sonarr.
type Quality struct {
	Server  int    `json:"server"`
	Profile int    `json:"profile"`
	Name    string `json:"name"`
	FourK   bool   `json:"fourK"`
	Usual   bool   `json:"usual"`
}

// RequestPage is a part of the requests.
type RequestPage struct {
	Items []Request `json:"items"`
	Page  int       `json:"page"`
	Pages int       `json:"pages"`
}

const (
	pictures     = "https://image.tmdb.org/t/p/"
	posterSize   = "w342"
	backdropSize = "w1280"
	photoSize    = "w185"
	maxBy        = 2
	maxCast      = 12
)

var picturePath = regexp.MustCompile(`^/[\w.-]+$`)

func picture(size, path string) string {
	if !picturePath.MatchString(path) {
		return ""
	}
	return pictures + size + path
}

// availability is written by the server as a number. A deleted title can be asked
// for again.
func availability(status int) string {
	switch status {
	case 2:
		return Pending
	case 3:
		return Processing
	case 4:
		return Partial
	case 5:
		return Available
	case 6:
		return Blocked
	}
	return None
}

// The states of a request, as the server numbers them.
const (
	statusPending   = 1
	statusApproved  = 2
	statusDeclined  = 3
	statusFailed    = 4
	statusCompleted = 5
)

type titleDTO struct {
	ID                        int
	MediaType                 string
	Title, Name               string // of a film, of a series
	ReleaseDate, FirstAirDate string
	PosterPath, BackdropPath  string
	MediaInfo                 *mediaDTO
}

func (d titleDTO) title(kind string) Title {
	name, date := d.Title, d.ReleaseDate
	if kind == Series {
		name, date = d.Name, d.FirstAirDate
	}
	t := Title{Kind: kind, ID: d.ID, Title: name, Poster: picture(posterSize, d.PosterPath), Availability: None}
	if len(date) >= 4 {
		t.Year, _ = strconv.Atoi(date[:4])
	}
	// The film and the series of the same number may be mistaken for each other.
	if d.MediaInfo != nil && (d.MediaInfo.MediaType == "" || d.MediaInfo.MediaType == kind) {
		t.Availability = availability(d.MediaInfo.Status)
	}
	return t
}

type listDTO struct {
	Page, TotalPages int
	Results          []titleDTO
}

type mediaDTO struct {
	MediaType        string
	TmdbID           int
	Status           int
	Status4k         int
	DownloadStatus   []downloadDTO
	DownloadStatus4k []downloadDTO
	Seasons          []seasonStatusDTO
	Requests         []requestDTO
}

type seasonStatusDTO struct{ SeasonNumber, Status, Status4k int }

type downloadDTO struct {
	Size, SizeLeft float64
	Episode        *struct{ SeasonNumber int }
}

type requestDTO struct {
	ID, Status  int
	Type        string
	Is4k        bool
	CreatedAt   string
	Media       *mediaDTO
	Seasons     []seasonStatusDTO
	RequestedBy *struct{ DisplayName string }
}

// request completes d with its title. media is that of the title, which a request
// read with it does not repeat.
func (d requestDTO) request(title Title, media *mediaDTO) Request {
	r := Request{ID: d.ID, Title: title, Seasons: []int{}, Created: d.CreatedAt, Progress: -1, FourK: d.Is4k, Cancellable: d.Status == statusPending}
	if d.RequestedBy != nil {
		r.By = d.RequestedBy.DisplayName
	}
	for _, s := range d.Seasons {
		r.Seasons = append(r.Seasons, s.SeasonNumber)
	}
	slices.Sort(r.Seasons)
	switch d.Status {
	case statusPending:
		r.State = "pending"
	case statusDeclined:
		r.State = "declined"
	case statusFailed:
		r.State = "failed"
	case statusCompleted:
		r.State = "completed"
	default:
		r.State = "approved"
	}
	if media == nil || d.Status != statusApproved {
		return r
	}
	status, downloads := media.Status, media.DownloadStatus
	if d.Is4k {
		status, downloads = media.Status4k, media.DownloadStatus4k
	}
	r.Progress = progress(downloads, r.Seasons)
	if availability(status) == Available && r.Progress < 0 {
		r.State = "completed"
	}
	return r
}

// progress is that of all the files of these seasons, or of a film without any.
func progress(downloads []downloadDTO, seasons []int) float64 {
	var size, left float64
	for _, d := range downloads {
		if d.Episode != nil && len(seasons) > 0 && !slices.Contains(seasons, d.Episode.SeasonNumber) {
			continue
		}
		size += max(0, d.Size)
		left += max(0, d.SizeLeft)
	}
	if size <= 0 {
		return -1
	}
	return min(1, max(0, (size-left)/size))
}

type detailDTO struct {
	titleDTO
	Overview    string
	Runtime     int
	VoteAverage float64
	Genres      []struct{ Name string }
	Seasons     []struct {
		SeasonNumber, EpisodeCount int
		Name                       string
	}
	VoteCount        int
	Tagline, Status  string
	CreatedBy        []struct{ Name string }
	NextEpisodeToAir *struct{ AirDate string }
	Credits          struct {
		Cast []struct{ Name, Character, ProfilePath string }
		Crew []struct{ Name, Job string }
	}
	Releases struct {
		Results []struct {
			Region string        `json:"iso_3166_1"`
			Dates  []releaseDate `json:"release_dates"`
		}
	}
}

// releaseDate has the kinds of TMDB.
type releaseDate struct {
	Date string `json:"release_date"`
	Type int
}

const (
	inCinemas = 3
	online    = 4
)

// regions are where the users of a language most likely are.
var regions = map[string]string{"fr": "FR", "en": "US"}

// day keeps the date of a time, or nothing.
func day(text string) string {
	if len(text) < len(time.DateOnly) {
		return ""
	}
	if _, err := time.Parse(time.DateOnly, text[:len(time.DateOnly)]); err != nil {
		return ""
	}
	return text[:len(time.DateOnly)]
}

// release is the first one of a kind in a region, or "".
func (d detailDTO) release(region string, kind int) string {
	first := ""
	for _, r := range d.Releases.Results {
		for _, one := range r.Dates {
			if at := day(one.Date); r.Region == region && one.Type == kind && at != "" && (first == "" || at < first) {
				first = at
			}
		}
	}
	return first
}

func (d detailDTO) about(kind, language string) About {
	a := About{Votes: d.VoteCount, Tagline: strings.TrimSpace(d.Tagline), By: []string{}, Cast: []Person{}}
	if kind == Movie {
		region := regions[language]
		a.Released = cmp.Or(d.release(region, inCinemas), day(d.ReleaseDate))
		a.Digital = d.release(region, online)
		for _, c := range d.Credits.Crew {
			if c.Job == "Director" && len(a.By) < maxBy {
				a.By = append(a.By, c.Name)
			}
		}
	} else {
		a.Released = day(d.FirstAirDate)
		a.State = map[string]string{"Returning Series": "running", "Ended": "ended", "Canceled": "canceled"}[d.Status]
		if d.NextEpisodeToAir != nil {
			a.Next = day(d.NextEpisodeToAir.AirDate)
		}
		for _, c := range d.CreatedBy[:min(len(d.CreatedBy), maxBy)] {
			a.By = append(a.By, c.Name)
		}
	}
	for _, c := range d.Credits.Cast[:min(len(d.Credits.Cast), maxCast)] {
		a.Cast = append(a.Cast, Person{c.Name, c.Character, picture(photoSize, c.ProfilePath)})
	}
	return a
}

func (d detailDTO) detail(kind, language string) Detail {
	title := d.title(kind)
	detail := Detail{
		Title: title, Availability4K: None, Overview: d.Overview, Backdrop: picture(backdropSize, d.BackdropPath),
		Rating: d.VoteAverage, Genres: []string{}, Seasons: []Season{}, Requests: []Request{},
		About: d.about(kind, language),
	}
	for _, g := range d.Genres {
		detail.Genres = append(detail.Genres, g.Name)
	}
	media := d.MediaInfo
	if media == nil {
		media = &mediaDTO{}
	}
	detail.Availability4K = availability(media.Status4k)
	if kind == Movie {
		detail.Minutes = d.Runtime
	} else {
		for _, s := range d.Seasons {
			if s.SeasonNumber > 0 && s.EpisodeCount > 0 { // the server refuses the others
				detail.Seasons = append(detail.Seasons, Season{
					Number: s.SeasonNumber, Name: s.Name, Episodes: s.EpisodeCount,
					Availability: media.season(s.SeasonNumber, false), Availability4K: media.season(s.SeasonNumber, true),
				})
			}
		}
	}
	for _, r := range media.Requests {
		if request := r.request(title, media); request.State != "declined" && request.State != "completed" {
			detail.Requests = append(detail.Requests, request)
		}
	}
	slices.SortFunc(detail.Requests, func(a, b Request) int { return cmp.Compare(b.ID, a.ID) })
	return detail
}

// season tells where one is, or its 4K version. The server may only know it from a
// request.
func (m *mediaDTO) season(number int, fourK bool) string {
	if availability(m.Status) == Blocked {
		return Blocked
	}
	for _, s := range m.Seasons {
		status := s.Status
		if fourK {
			status = s.Status4k
		}
		if known := availability(status); s.SeasonNumber == number && known != None {
			return known
		}
	}
	asked := None
	for _, r := range m.Requests {
		if r.Is4k != fourK || !slices.ContainsFunc(r.Seasons, func(s seasonStatusDTO) bool { return s.SeasonNumber == number }) {
			continue
		}
		switch r.Status {
		case statusPending:
			asked = Pending
		case statusApproved, statusFailed:
			return Processing
		}
	}
	return asked
}
