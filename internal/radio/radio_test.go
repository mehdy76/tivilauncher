package radio

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKeeps(t *testing.T) {
	file := filepath.Join(t.TempDir(), "radio.json")
	r, err := New(file, []Custom{{Name: "Chez moi", URL: "https://example.com/a.mp3"}, {Name: "Twice", URL: "https://example.com/a.mp3"}})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(r.State().Stations); n != len(builtIn)+1 {
		t.Fatalf("%d stations", n)
	}
	if err := r.Play(""); err != nil || r.State().Playing != "franceinter" {
		t.Fatalf("without a last one: %v, %q", err, r.State().Playing)
	}
	if err := r.Play("fip"); err != nil {
		t.Fatal(err)
	}
	if err := r.SetFavourite("nova", true); err != nil {
		t.Fatal(err)
	}
	if !r.Stop() || r.Stop() || r.Playing() {
		t.Fatal("stop")
	}
	r, err = New(file, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := r.State()
	if s.Playing != "" || s.Last != "fip" || s.Stations[0].ID != "nova" || !s.Stations[0].Favourite {
		t.Fatalf("after a restart: %+v", s)
	}
	if err := r.Play(""); err != nil || r.State().Playing != "fip" {
		t.Fatal("the last one")
	}
	if !errors.Is(r.Play("nothing"), ErrUnknown) || !errors.Is(r.SetFavourite("nothing", true), ErrUnknown) {
		t.Fatal("an unknown station")
	}
	if err := r.SetFavourite("nova", false); err != nil || r.State().Stations[0].ID != "franceinter" {
		t.Fatal("not a favourite any more")
	}
}

func TestBuiltIn(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range builtIn {
		if seen[s.ID] || s.Name == "" || !strings.HasPrefix(s.URL, "https://") {
			t.Errorf("%+v", s)
		}
		seen[s.ID] = true
	}
}

func TestDamagedFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "radio.json")
	if err := os.WriteFile(file, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := New(file, nil)
	if err == nil || len(r.State().Stations) == 0 {
		t.Fatal("it must say so, and work all the same")
	}
}
