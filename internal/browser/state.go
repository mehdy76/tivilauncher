// Package browser holds what the browser of the TV and the home screen share: the
// favourite sites, and how they talk to each other.
package browser

// Site is a favourite.
type Site struct {
	URL    string `json:"url"`
	Name   string `json:"name"`
	Image  string `json:"image"`  // its icon as a data: address, possibly empty
	Pinned bool   `json:"pinned"` // it is also an application of the home screen
}

// State is what the interface shows.
type State struct {
	Sites []Site `json:"sites"`
	// Recent are the last pages seen, the latest first, without the favourites.
	Recent []Site `json:"recent"`
	// Blocker hides advertisements and trackers, except on the sites allowed.
	Blocker bool `json:"blocker"`
	// Search is the engine in use, one of Engines.
	Search string `json:"search"`
	// Cookies tells what becomes of the banners about cookies: "hidden", "shown", or ""
	// when no extension can hide them.
	Cookies string `json:"cookies"`
}
