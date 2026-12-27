package files

import (
	"context"
	"encoding/json"
	"io/fs"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"tivilauncher/internal/module"
)

// fakePictures can show the JPEG files.
type fakePictures struct{ folders []string }

func (f fakePictures) Folders() []string { return f.folders }
func (fakePictures) Picture(folder string, file fs.FileInfo) module.Picture {
	if filepath.Ext(file.Name()) != ".jpg" {
		return module.Picture{}
	}
	return module.Picture{ID: "id of " + file.Name(), Taken: time.UnixMilli(5)}
}
func (fakePictures) Cover(_ context.Context, folder string) string {
	return "cover of " + filepath.Base(folder)
}
func (fakePictures) Taken(string) time.Time { return time.UnixMilli(7) }

func TestPictures(t *testing.T) {
	folder := t.TempDir()
	write(t, filepath.Join(folder, "a.jpg"), 1)
	write(t, filepath.Join(folder, "b.heic"), 1)
	write(t, filepath.Join(folder, "c.txt"), 1)
	const share = `\\nas\photos`
	system := &fakeSystem{root: folder, list: []Drive{{filepath.VolumeName(folder) + `\`, "fixed"}}}
	saved := module.Settings(&Settings{Phones: true, Favourites: []string{folder, share + `\Été`, `\\elsewhere\share`}})
	h := &hosted{service: newService(system), host: module.Host{
		Log: slog.New(slog.DiscardHandler), Changed: func() {},
		Settings: func() module.Settings { return saved }, Save: func(s module.Settings) { saved = s },
	}}
	h.service.pictures = fakePictures{[]string{share}}
	call := func(method, path string) (any, string) {
		t.Helper()
		argument, err := json.Marshal(map[string]string{"path": path})
		if err != nil {
			t.Fatal(err)
		}
		got, err := h.Call(t.Context(), method, argument)
		if err != nil {
			return nil, "refused"
		}
		text, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		return got, string(text)
	}

	if got, _ := call("start", ""); !slices.Equal(got.(Start).Photos, []string{share}) || len(got.(Start).Favourites) != 2 {
		t.Errorf("start = %+v", got)
	}
	got, _ := call("list", folder)
	for _, entry := range got.(Listing).Entries {
		want := Entry{Name: entry.Name, Kind: entry.Kind, Size: 1, Modified: entry.Modified}
		if entry.Name == "a.jpg" {
			want.Picture, want.Taken = "id of a.jpg", 5
		}
		if entry != want {
			t.Errorf("entry = %+v", entry)
		}
	}
	if _, text := call("cover", folder); text != `"cover of `+filepath.Base(folder)+`"` {
		t.Error(text)
	}
	if _, text := call("taken", filepath.Join(folder, "a.jpg")); text != "7" {
		t.Error(text)
	}

	// The shares chosen for the photos, and no others.
	for path, want := range map[string]bool{share: true, share + `\Été`: true, `\\NAS\photos\x`: true, `\\nas\photos2`: false, `\\nas\elsewhere`: false, share + `\..\elsewhere`: false} {
		if _, err := h.service.allowed(path, false); (err == nil) != want {
			t.Errorf("%s: %v", path, err)
		}
		if _, err := h.service.allowed(path, true); err == nil {
			t.Errorf("a phone may see %s", path)
		}
	}
	h.service.pictures = fakePictures{[]string{filepath.Join(folder, "a.jpg")}} // whatever is chosen
	if got := h.service.rename(t.Context(), folder, "x", false); got != Protected {
		t.Errorf("a chosen folder is renamed: %s", got)
	}

	// Phones are told nothing of all that.
	h.service.pictures = fakePictures{[]string{share}}
	for _, method := range []string{"phone-start", "phone-list"} {
		if _, text := call(method, folder); strings.Contains(text, "nas") || strings.Contains(text, "id of") || strings.Contains(text, "taken") || text == "refused" {
			t.Errorf("%s = %s", method, text)
		}
	}
	for _, method := range []string{"phone-cover", "phone-taken"} {
		if _, text := call(method, folder); text != "refused" {
			t.Errorf("%s = %s", method, text)
		}
	}
	if got, _ := call("phone-list", share); got.(Listing).Status != Failed {
		t.Errorf("a phone lists the share: %+v", got)
	}
}

func TestVideos(t *testing.T) {
	s := Videos.New(module.Host{})
	if data, err := json.Marshal(s.State()); err != nil || string(data) != "{}" || s.Tool("fr").Name != "" {
		t.Errorf("%s, %v", data, err)
	}
	if _, err := s.Call(t.Context(), "list", nil); err == nil {
		t.Error("it lists by itself")
	}
}
