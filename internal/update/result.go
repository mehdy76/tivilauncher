package update

import (
	"encoding/json"
	"os"
	"path/filepath"

	"tivilauncher/internal/atomicfile"
)

// TaskName is the scheduled task that installs what the launcher downloaded. It
// takes no input: it only installs a signed and newer release.
const TaskName = "TiviLauncherUpdate"

// Installing is held during an installation, until the new version works or the
// previous one is back.
const Installing = `Local\TiviLauncherInstalling`

// Usable is held by a launcher whose home screen works.
func Usable(version string) string { return `Local\TiviLauncherUsable-` + version }

// CheckCommand makes a program end at once, to prove that it starts.
const CheckCommand = "check"

const resultName = "update.json"

// Result tells how the last installation went. It is in the directory of the
// programs, where only administrators can write.
type Result struct {
	Version string `json:"version"`
	Error   string `json:"error,omitempty"` // the previous version is back
}

// ReadResult returns nothing if there is no result.
func ReadResult(dir string) Result {
	var r Result
	if data, err := os.ReadFile(filepath.Join(dir, resultName)); err == nil {
		_ = json.Unmarshal(data, &r)
	}
	return r
}

// Write replaces the last result.
func (r Result) Write(dir string) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return atomicfile.Write(filepath.Join(dir, resultName), data)
}

// RemoveResult forgets the last result.
func RemoveResult(dir string) error { return os.Remove(filepath.Join(dir, resultName)) }
