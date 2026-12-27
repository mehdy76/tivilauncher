// Package photos serves the pictures of the PC to the page: those of the folders chosen
// for the screensaver, and those that internal/files lists. It only reads them.
package photos

// Statuses of the library.
const (
	StatusUnconfigured = "unconfigured" // no folder was chosen
	StatusScanning     = "scanning"     // looking for the first time, nothing to show yet
	StatusReady        = "ready"
	StatusEmpty        = "empty"       // the folders hold no photo
	StatusUnreachable  = "unreachable" // none of the folders answers
)

// State is what the snapshot tells of the chosen folders, for the screensaver.
type State struct {
	Status string `json:"status"`
	// Sample are some photos taken at random.
	Sample []string `json:"sample"`
}
