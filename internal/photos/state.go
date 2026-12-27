// Package photos shows the pictures of the folders that the user chose. It only
// reads them: nothing is ever written, renamed or deleted there.
package photos

// Statuses of the library.
const (
	StatusUnconfigured = "unconfigured" // no folder was chosen
	StatusScanning     = "scanning"     // looking for the first time, nothing to show yet
	StatusReady        = "ready"
	StatusEmpty        = "empty"       // the folders hold no photo
	StatusUnreachable  = "unreachable" // none of the folders answers
)

// State is what the snapshot tells of the library. The lists are asked for.
type State struct {
	Status string `json:"status"`
	// Revision grows when the lists have changed.
	Revision int `json:"revision"`
	Count    int `json:"count"`
	// Skipped are the HEIC photos, which WebView2 cannot show.
	Skipped int `json:"skipped"`
	// Busy while the folders are being read.
	Busy bool `json:"busy"`
	// Sample are some photos taken at random, for the screensaver.
	Sample []string `json:"sample"`
}

// Album is a folder that holds photos.
type Album struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
	Cover string `json:"cover"` // the id of a photo
}

// Photo is one of an album.
type Photo struct {
	ID string `json:"id"`
	// Taken is when, as "2026-12-27T21:30:00" in the time of the place: from the
	// camera, else from the file.
	Taken string `json:"taken"`
}
