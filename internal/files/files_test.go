package files

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEmptyFolderIsAList(t *testing.T) {
	s, _, folder := fake(t)
	data, err := json.Marshal(s.list(t.Context(), folder, false))
	if want := `{"status":"ready","entries":[],"hidden":0,"cut":false}`; err != nil || string(data) != want {
		t.Errorf("got %s, %v", data, err)
	}
}

func TestLargeFolderIsCut(t *testing.T) {
	_, _, folder := fake(t)
	for i := range 600 { // more than a batch
		write(t, filepath.Join(folder, strings.Repeat("a", i%7+1)+string(rune('a'+i%26))+time.Duration(i).String()), 0)
	}
	if got, err := read(t.Context(), folder, false, 1000); err != nil || len(got.Entries) != 600 || got.Cut {
		t.Errorf("%d entries, cut %v, %v", len(got.Entries), got.Cut, err)
	}
	if got, err := read(t.Context(), folder, false, 550); err != nil || len(got.Entries) != 550 || !got.Cut {
		t.Errorf("%d entries, cut %v, %v", len(got.Entries), got.Cut, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := read(ctx, folder, false, 1000); !errors.Is(err, context.Canceled) {
		t.Errorf("goes on after it was given up: %v", err)
	}
}

func TestKinds(t *testing.T) {
	for name, want := range map[string]Kind{
		"a.mkv": Video, "A.JPG": Picture, "b.tar.gz": Archive, "c.flac": Music, "d.fr.srt": Subtitle, "e.pdf": Document,
		"setup.exe": Program, "README": Other, ".gitignore": Other, "film.mkv.exe": Program, "x.": Other,
	} {
		if got := kindOf(name); got != want {
			t.Errorf("%s = %s", name, got)
		}
	}
}
