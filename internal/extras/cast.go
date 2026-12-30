package extras

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// CastVersion is that of our package of UxPlay, which receives AirPlay. Change it, the
// size and the hash together: see packaging/uxplay.
const CastVersion = "1.74-1"

// Cast is UxPlay with what it needs of GStreamer. It is under the GPL: downloaded when the
// option is first turned on, never shipped.
var Cast = Extra{
	Name:  "UxPlay",
	url:   "https://github.com/mehdy76/tivilauncher/releases/download/uxplay-" + CastVersion + "/uxplay-" + CastVersion + "-windows-x64.zip",
	size:  72012554,
	hash:  "93a8799caf2d0dd1d1c414dd4396ff2971ad5e9f619df04def8766ce497ed199",
	whole: true,
}

// CastProgram is where the zip has the program.
const CastProgram = `bin\uxplay.exe`

// CastInstalled reports whether dir holds this version.
func CastInstalled(dir string) bool {
	data, err := os.ReadFile(filepath.Join(dir, versionFile))
	if err != nil || strings.TrimSpace(string(data)) != CastVersion {
		return false
	}
	info, err := os.Stat(filepath.Join(dir, CastProgram))
	return err == nil && info.Mode().IsRegular()
}

// InstallCast downloads it and puts it in dir, for the current account.
func InstallCast(ctx context.Context, dir string, progress func(done, total int64)) error {
	return Cast.unpack(ctx, newHTTPClient(), dir, CastVersion, progress)
}
