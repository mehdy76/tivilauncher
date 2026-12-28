package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Folders as pasted, twice for one of them, and what is kept.
var (
	pastedFolders = []string{`"/srv/Photos/"`, " /mnt/partage/Vacances ", "/srv/Photos", ""}
	keptFolders   = []string{"/srv/Photos", "/mnt/partage/Vacances"}
)

func TestComposeAndSplit(t *testing.T) {
	for _, args := range [][]string{{"--x", "two words", `q"uote`}, {""}, {"it's", `a\b`, "$HOME", "*", "é"}, nil} {
		got, err := split(compose(args))
		if err != nil || !slices.Equal(got, args) {
			t.Errorf("%q became %q, %v", args, got, err)
		}
	}
	for line, want := range map[string][]string{
		`  --a   b `: {"--a", "b"}, `"a b"c 'd "e'`: {"a bc", `d "e`}, `a\ b "\n\""`: {"a b", `\n"`}, `$HOME ;x`: {"$HOME", ";x"},
	} {
		if got, err := split(line); err != nil || !slices.Equal(got, want) {
			t.Errorf("%q gave %q, %v", line, got, err)
		}
	}
	for _, line := range []string{`"a`, `'a`, `a\`} {
		if _, err := split(line); err == nil {
			t.Errorf("%q accepted", line)
		}
	}
}

func TestParts(t *testing.T) {
	c := &Config{data: t.TempDir()}
	if parts := c.parts(); len(parts) != 2 || parts[0].Name != partListen || parts[0].MB < listenMB || parts[1] != (Part{partSpeak, speakMB}) {
		t.Errorf("%+v", parts)
	}
	if c.InstallPart(context.Background(), "../x") {
		t.Error("installed something unknown")
	}
	if _, err := os.Stat(filepath.Join(c.data, "logs", "config.log")); err != nil {
		t.Error("the reason is nowhere", err)
	}
}
