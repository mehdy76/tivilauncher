package stats

import (
	"maps"
	"slices"
	"testing"
)

func TestOwnProcesses(t *testing.T) {
	list := []process{
		{id: 10, name: "tivilauncher.exe", created: 100},
		{id: 11, parent: 10, name: webView, created: 110},
		{id: 12, parent: 11, name: "MsEdgeWebView2.exe", created: 120},
		{id: 13, parent: 10, name: "VacuumTube.exe", created: 130}, // an application it opened
		{id: 14, parent: 13, name: webView, created: 140},          // and its web view
		{id: 15, name: "tivilauncher-bridge.exe", created: 50},
		{id: 16, parent: 10, name: webView, created: 90}, // older than its parent: a reused number
		{id: 17, parent: 17, name: webView, created: 90}, // its own parent
		{id: 20, name: "go.test.exe", created: 1},
	}
	got := slices.Sorted(maps.Keys(ownProcesses(list, 20)))
	if want := []uint32{10, 11, 12, 15, 20}; !slices.Equal(got, want) {
		t.Errorf("own = %v, want %v", got, want)
	}
}

func TestWorst(t *testing.T) {
	if got := worst(worst("", RefusedElevated), RefusedUser); got != RefusedElevated {
		t.Errorf("worst = %q", got)
	}
	if got := worst(RefusedSystem, RefusedOwn); got != RefusedOwn {
		t.Errorf("worst = %q", got)
	}
}
