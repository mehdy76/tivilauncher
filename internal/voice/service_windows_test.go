package voice

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCores(t *testing.T) {
	if n := cores(); n < 1 || n > 512 {
		t.Errorf("%d cores", n)
	}
}

func TestModelFor(t *testing.T) {
	dir := t.TempDir()
	add := func(name string) {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	add(fastModel)
	if Models(dir) != nil || modelFor(dir, "accurate", true) != "" || modelFor(dir, "", false) != fastModel {
		t.Error("only the fast one is installed")
	}
	add(accurateModel)
	if len(Models(dir)) != 3 {
		t.Error("both are installed")
	}
	for _, c := range []struct {
		wanted   string
		powerful bool
		want     string
	}{
		{"", false, fastModel}, {"auto", true, accurateModel}, {"fast", true, fastModel}, {"accurate", false, accurateModel},
	} {
		if got := modelFor(dir, c.wanted, c.powerful); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
}

func TestWithoutHint(t *testing.T) {
	hint := Names{Apps: []string{"YouTube", "Twitch"}, Channels: []string{"ZeratoR", "Squeezie"}}.Hint("fr")
	if got := withoutHint(" YouTube, Twitch, ZeratoR.", hint); got != "" {
		t.Errorf("%q", got)
	}
	for _, text := range []string{"Lance ZeratoR.", "Squeezie", "Cherche ZeratoR, Squeezie, et Ponce"} {
		if got := withoutHint(text, hint); got != text {
			t.Errorf("%q gave %q", text, got)
		}
	}
}

// A server that cannot start leaves the way to whisper-cli.
func TestServerThatFails(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "whisper-server.exe"), []byte("no program"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := newServer(whisper{dir: dir}, idleTime)
	if !s.available() || s.warm() == nil {
		t.Error("started")
	}
	if _, err := s.transcribe(t.Context(), nil, "fr", ""); err == nil {
		t.Error("transcribed")
	}
	s.close()
}

func TestOnce(t *testing.T) {
	for heard, want := range map[string]string{
		"Lance Jellyfin. Lance Jellyfin.":                    "Lance Jellyfin.",
		"Ponce est en direct ? Ponce est en direct ?":        "Ponce est en direct ?",
		"Mets la suite. Monte le son.":                       "Mets la suite. Monte le son.",
		"Va sur arte.tv.":                                    "Va sur arte.tv.",
		"Vingt et un. Vingt et un. Vingt-deux. Vingt et un.": "Vingt et un. Vingt et un. Vingt-deux. Vingt et un.",
	} {
		if got := clean(heard); got != want {
			t.Errorf("%q gave %q", heard, got)
		}
	}
}

func TestPositions(t *testing.T) {
	for seconds, want := range map[int]int{2: 768, 20: 1064, 60: 1500} {
		if got := positions(seconds * Rate); got != want {
			t.Errorf("%d s: %d", seconds, got)
		}
	}
}
