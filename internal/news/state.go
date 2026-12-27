// Package news reads the headlines of the sources that the user chose, from their
// RSS and Atom feeds.
package news

// Status is where the reading of the feeds stands.
type Status string

// The values are a closed set, that the frontend knows.
const (
	StatusLoading Status = "loading"
	StatusReady   Status = "ready"
	StatusOffline Status = "offline" // no feed answered; Articles may be old
	StatusEmpty   Status = "empty"   // no source is chosen
)

// Article is one piece of news. Texts are plain, without HTML.
type Article struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Summary   string `json:"summary"`
	Source    string `json:"source"` // ID of the Feed
	Name      string `json:"name"`   // of the source
	Topic     string `json:"topic"`
	Image     string `json:"image"`     // an address, possibly empty
	URL       string `json:"url"`       // of the page to read
	Published string `json:"published"` // RFC 3339, empty when unknown
}

// Feed is a source, of the built-in list or added by the user.
type Feed struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Topic    string `json:"topic"`    // "general", "tech", "games", "sport", "world", "science", "culture" or "custom"
	Language string `json:"language"` // two letters, empty when unknown
	Enabled  bool   `json:"enabled"`
	Custom   bool   `json:"custom"` // added by the user, who can remove it
}

// State is what the interface shows. The latest article comes first.
type State struct {
	Status   Status    `json:"status"`
	Articles []Article `json:"articles"`
	Feeds    []Feed    `json:"feeds"`
	Updated  string    `json:"updated"` // RFC 3339, empty before the first reading
}
