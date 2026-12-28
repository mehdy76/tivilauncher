package media

import (
	"path"
	"slices"
	"strings"
	"unicode"
)

const webView = "msedgewebview2"

// ours show their pages with Edge.
var ours = []string{"tivilauncher-twitch", "tivilauncher-browser"}

// mpv plays for our player of videos, and does not tell for which program either. Its
// whole name, not to take another player built on it for ours.
const (
	videoPlayer = "tivilauncher-video"
	engine      = "mpv.exe"
)

// matches reports whether a media session belongs to the program exe. Windows
// identifies the application by the name of its program, or by a name that it
// chose, such as rocks.shy.VacuumTube.
func matches(appID, exe string) bool {
	// Either separator, for the tests to read Windows paths anywhere.
	name := exe[strings.LastIndexAny(exe, `\/`)+1:]
	name = strings.ToLower(strings.TrimSuffix(name, path.Ext(name)))
	appID = strings.ToLower(appID)
	// Edge plays for our own programs, and does not tell for which.
	return hasWord(appID, name) || (slices.Contains(ours, name) && hasWord(appID, webView)) ||
		(name == videoPlayer && appID == engine)
}

// hasWord looks for a name that is not a part of a longer one: "msedge" is not
// in "msedgewebview2.exe".
func hasWord(text, name string) bool {
	if name == "" {
		return false
	}
	inWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	for from := 0; ; {
		i := strings.Index(text[from:], name)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(name)
		before, after := []rune(text[:start]), []rune(text[end:])
		if (len(before) == 0 || !inWord(before[len(before)-1])) && (len(after) == 0 || !inWord(after[0])) {
			return true
		}
		from = end
	}
}
