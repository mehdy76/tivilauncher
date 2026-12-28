package voice

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// enoughCores is from how many cores the accurate model answers within about
// four seconds; see the measures of docs/voice.md.
const enoughCores = 12

// Powerful tells whether this PC can use the accurate model.
var Powerful = sync.OnceValue(func() bool { return cores() >= enoughCores })

// cores counts the real ones: two threads of the same core hardly help here.
func cores() int {
	// The threads of one core list the same siblings.
	found, _ := filepath.Glob("/sys/devices/system/cpu/cpu[0-9]*/topology/thread_siblings_list")
	siblings := map[string]bool{}
	for _, file := range found {
		if list, err := os.ReadFile(file); err == nil {
			siblings[strings.TrimSpace(string(list))] = true
		}
	}
	return len(siblings)
}
