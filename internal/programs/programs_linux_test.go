package programs

import (
	"slices"
	"strings"
	"testing"
)

func TestNames(t *testing.T) {
	sorted := slices.Sorted(slices.Values(All))
	if len(slices.Compact(sorted)) != len(All) {
		t.Errorf("a program twice: %q", All)
	}
	for _, name := range append([]string{BridgeWindowless, ShellWindowless}, All...) {
		if !slices.Contains(All, name) || strings.Contains(name, ".") {
			t.Errorf("%q", name)
		}
	}
	t.Setenv("HOME", "/tmp")
	if dir, err := Dir(); dir != "/usr/lib/tivilauncher" || err != nil {
		t.Errorf("dir = %s, %v", dir, err)
	}
}
