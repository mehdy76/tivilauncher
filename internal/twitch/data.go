package twitch

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// What ends up in a URL or on a command line is checked against these.
var (
	loginPattern    = regexp.MustCompile(`^[a-z0-9_]{1,25}$`)
	idPattern       = regexp.MustCompile(`^[0-9]{1,20}$`)
	clipPattern     = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)
	languagePattern = regexp.MustCompile(`^([a-z]{2}|other)$`)
)

// ValidLogin tells whether a text can be the name of a channel in addresses.
func ValidLogin(login string) bool { return loginPattern.MatchString(login) }

// ValidVideo tells the same of the identifier of a video.
func ValidVideo(id string) bool { return idPattern.MatchString(id) }

// ValidClip tells the same of the identifier of a clip.
func ValidClip(id string) bool { return clipPattern.MatchString(id) }

// Page is a part of a list. The same item may be in two pages, as the lists move
// all the time.
type Page[T any] struct {
	Items []T `json:"items"` // must not be modified
	// Cursor gives the next page. It is empty after the last one, but not always:
	// the last page may be an empty one.
	Cursor string `json:"cursor"`
	Total  int    `json:"total"` // 0 when Twitch does not say
}

// list is how Twitch answers.
type list[T any] struct {
	Data       []T `json:"data"`
	Total      int `json:"total"`
	Pagination struct {
		Cursor string `json:"cursor"`
	} `json:"pagination"`
}

// convert keeps what the function accepts.
func convert[From, To any](from list[From], accept func(From) (To, bool)) Page[To] {
	page := Page[To]{Items: make([]To, 0, len(from.Data)), Cursor: from.Pagination.Cursor, Total: from.Total}
	for _, item := range from.Data {
		if converted, ok := accept(item); ok {
			page.Items = append(page.Items, converted)
		}
	}
	return page
}

// date is in milliseconds since 1970, as in JavaScript, or 0.
func date(text string) int64 {
	at, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return 0
	}
	return at.UnixMilli()
}

// notNil gives the interface an empty list rather than null.
func notNil(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

// imageHosts are the ones Twitch keeps its pictures on.
var imageHosts = []string{"static-cdn.jtvnw.net", "clips-media-assets.twitch.tv", "clips-media-assets2.twitch.tv"}

// image returns an address that is safe to show, or nothing. Some have a place for
// the size, written in two ways.
func image(template string, width, height int) string {
	w, h := fmt.Sprint(width), fmt.Sprint(height)
	address := strings.NewReplacer("%{width}", w, "%{height}", h, "{width}", w, "{height}", h).Replace(template)
	link, err := url.Parse(address)
	if err != nil || link.Scheme != "https" || link.User != nil || !slices.Contains(imageHosts, link.Host) {
		return ""
	}
	return link.String()
}

// thumbnailPeriod is how often Twitch renews the pictures, at an unchanged
// address: without a parameter, the first one would stay.
const thumbnailPeriod = 5 * time.Minute

func (c *client) thumbnail(template string) string {
	address := image(template, 640, 360)
	if address == "" {
		return ""
	}
	return fmt.Sprintf("%s?t=%d", address, c.now().Unix()/int64(thumbnailPeriod.Seconds()))
}

// boxArtSize is what the search puts in the address, instead of a place for it.
var boxArtSize = regexp.MustCompile(`-[0-9]+x[0-9]+(\.[a-z]+)$`)

// boxArt returns the picture of a category, large enough for a TV.
func boxArt(address string) string {
	return image(boxArtSize.ReplaceAllString(address, "-{width}x{height}$1"), 285, 380)
}
