package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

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

const (
	resultName     = "update.json"
	resultInterval = 300 * time.Millisecond
)

// Result tells how the last installation went. It is where only administrators can
// write: resultFile gives the place, from the directory of the programs.
type Result struct {
	Version string `json:"version"`
	Error   string `json:"error,omitempty"` // the previous version is back
}

// ReadResult returns nothing if there is no result.
func ReadResult(dir string) Result {
	var r Result
	if data, err := os.ReadFile(resultFile(dir)); err == nil {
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
	path := resultFile(dir)
	if err := atomicfile.Write(path, data); err != nil {
		return err
	}
	return share(path)
}

// RemoveResult forgets the last result.
func RemoveResult(dir string) error { return os.Remove(resultFile(dir)) }

func modified(dir string) time.Time {
	info, err := os.Stat(resultFile(dir))
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

// awaitResult waits for a result other than the one of before. ended, which may be nil,
// tells that the installation stopped, maybe before it could write one.
func awaitResult(ctx context.Context, dir string, before time.Time, version string, ended <-chan error) error {
	for stopped := false; ; {
		var end error
		select {
		case <-ctx.Done():
			return fmt.Errorf("installation: %w", ctx.Err())
		case end = <-ended:
			stopped, ended = true, nil
		case <-time.After(resultInterval):
		}
		if !modified(dir).Equal(before) {
			result := ReadResult(dir)
			if result.Error != "" {
				return errors.New(result.Error)
			}
			if result.Version == version {
				return nil
			}
		}
		if stopped {
			return fmt.Errorf("the installation did not start: %w", errors.Join(end, errors.New("no result")))
		}
	}
}
