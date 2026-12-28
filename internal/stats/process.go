package stats

import (
	"cmp"
	"slices"
	"strings"
)

// webView is the program that draws the pages of a Wails application.
const webView = "msedgewebview2.exe"

// process is what the list of Windows says of one process.
type process struct {
	id, parent, session uint32
	name                string // of the executable file
	created             int64  // FILETIME
	busy                int64  // processor time so far, in 100 ns
	memory              uint64
	threads, handles    int
}

// ownProcesses are those of TiviLauncher: its programs, and the web views that
// they started. The applications that it opens are not.
func ownProcesses(list []process, self uint32) map[uint32]bool {
	byID := make(map[uint32]process, len(list))
	for _, p := range list {
		byID[p.id] = p
	}
	ours := func(p process) bool {
		return p.id == self || strings.HasPrefix(strings.ToLower(p.name), "tivilauncher")
	}
	own := make(map[uint32]bool)
	for _, p := range list {
		at := p
		// The bound guards against a loop made of reused numbers.
		for range 8 {
			if ours(at) {
				own[p.id] = true
				break
			}
			parent, ok := byID[at.parent]
			// A parent that started later is another process with an old number.
			if !between(p.name, at.name) || !ok || parent.created > at.created {
				break
			}
			at = parent
		}
	}
	return own
}

// between tells whether a process is a link from a web view to its program. On
// Linux, WebKitGTK may run its pages in a sandbox, bwrap, which alone says
// nothing: other applications start in one too.
func between(leaf, name string) bool {
	webKit := func(name string) bool { return strings.HasPrefix(name, "WebKit") && strings.HasSuffix(name, "Process") }
	return strings.EqualFold(name, webView) || webKit(name) || webKit(leaf) && (name == "bwrap" || name == "xdg-dbus-proxy")
}

// ownID groups the processes of TiviLauncher under one line.
const ownID = "tivilauncher"

func programID(p process, own map[uint32]bool) string {
	if own[p.id] {
		return ownID
	}
	return strings.ToLower(p.name)
}

// worst keeps the strongest reason not to end a program: one is enough.
func worst(a, b string) string {
	rank := func(reason string) int {
		return slices.Index([]string{"", RefusedUser, RefusedElevated, RefusedSystem, RefusedOwn}, reason)
	}
	if rank(b) > rank(a) {
		return b
	}
	return a
}

// sortPrograms puts them in a stable order, the heaviest first.
func sortPrograms(programs []Program) {
	slices.SortFunc(programs, func(a, b Program) int {
		return cmp.Or(cmp.Compare(b.Memory, a.Memory), strings.Compare(a.ID, b.ID))
	})
}
