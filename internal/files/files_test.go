package files

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/module"
)

// fakeSystem has the disk of the tests, and what a test adds.
type fakeSystem struct {
	list   []Drive
	usual  []Place
	answer func(root string) (Volume, error)
	root   string   // of the test: nothing is deleted out of it
	closed []string // private
	noBin  bool
	binned []string
}

func (f *fakeSystem) private() []string { return f.closed }
func (f *fakeSystem) anchors() []string { return nil }

// attributes hides nothing above the folder of the tests, which is in a hidden one.
func (f *fakeSystem) attributes(path string) (uint32, error) {
	if temp, err := finalPath(os.TempDir()); err != nil || under(temp, path) || under(os.TempDir(), path) {
		return 0, err
	}
	return windowsSystem{}.attributes(path)
}

// recycle deletes: a test leaves nothing in the bin of the PC.
func (f *fakeSystem) recycle(path string) (bool, error) {
	if f.noBin {
		return true, nil
	}
	f.binned = append(f.binned, filepath.Base(path))
	return false, f.erase(path)
}

func (f *fakeSystem) erase(path string) error {
	if f.root == "" || !under(path, f.root) || under(f.root, path) {
		panic("a test would delete " + path)
	}
	return os.RemoveAll(path)
}

func (f *fakeSystem) drives() []Drive                    { return f.list }
func (f *fakeSystem) places() []Place                    { return f.usual }
func (f *fakeSystem) volume(root string) (Volume, error) { return f.answer(root) }

func fake(t *testing.T) (*service, *fakeSystem, string) {
	t.Helper()
	folder := t.TempDir()
	system := &fakeSystem{root: folder, list: []Drive{{filepath.VolumeName(folder) + `\`, "fixed"}, {`X:\`, "removable"}}}
	return newService(system), system, folder
}

func write(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
		t.Fatal(err)
	}
}

func hide(t *testing.T, path string, attribute uint32) {
	t.Helper()
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.SetFileAttributes(name, attribute); err != nil {
		t.Fatal(err)
	}
}

func TestList(t *testing.T) {
	s, _, folder := fake(t)
	write(t, filepath.Join(folder, "Film.MKV"), 300)
	write(t, filepath.Join(folder, "photo.jpeg"), 0)
	write(t, filepath.Join(folder, "secret.txt"), 1)
	write(t, filepath.Join(folder, "pagefile.sys"), 1)
	hide(t, filepath.Join(folder, "secret.txt"), syscall.FILE_ATTRIBUTE_HIDDEN)
	hide(t, filepath.Join(folder, "pagefile.sys"), syscall.FILE_ATTRIBUTE_SYSTEM)
	if err := os.Mkdir(filepath.Join(folder, "Série.mkv"), 0o700); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2024, 5, 6, 7, 8, 9, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(folder, "Film.MKV"), when, when); err != nil {
		t.Fatal(err)
	}

	got := s.list(t.Context(), folder, false, false)
	if got.Status != Ready || got.Hidden != 2 || got.Cut || len(got.Entries) != 3 {
		t.Fatalf("listing = %+v", got)
	}
	find := func(name string) Entry {
		i := slices.IndexFunc(got.Entries, func(e Entry) bool { return e.Name == name })
		if i < 0 {
			t.Fatalf("no %s in %+v", name, got.Entries)
		}
		return got.Entries[i]
	}
	if e := find("Film.MKV"); e != (Entry{Name: "Film.MKV", Kind: Video, Size: 300, Modified: when.UnixMilli()}) {
		t.Errorf("film = %+v", e)
	}
	if e := find("Série.mkv"); e.Kind != Folder || e.Size != 0 {
		t.Errorf("a folder with the name of a film = %+v", e)
	}
	got = s.list(t.Context(), folder, true, false)
	if e := find("secret.txt"); !e.Hidden || got.Hidden != 0 || len(got.Entries) != 5 {
		t.Errorf("with the hidden ones: %+v", got)
	}
}

func TestEmptyFolderIsAList(t *testing.T) {
	s, _, folder := fake(t)
	data, err := json.Marshal(s.list(t.Context(), folder, false, false))
	if want := `{"status":"ready","entries":[],"hidden":0,"cut":false}`; err != nil || string(data) != want {
		t.Errorf("got %s, %v", data, err)
	}
}

func TestLargeFolderIsCut(t *testing.T) {
	_, _, folder := fake(t)
	for i := range 600 { // more than a batch
		write(t, filepath.Join(folder, strings.Repeat("a", i%7+1)+string(rune('a'+i%26))+time.Duration(i).String()), 0)
	}
	if got, err := read(t.Context(), folder, false, 1000, nil); err != nil || len(got.Entries) != 600 || got.Cut {
		t.Errorf("%d entries, cut %v, %v", len(got.Entries), got.Cut, err)
	}
	if got, err := read(t.Context(), folder, false, 550, nil); err != nil || len(got.Entries) != 550 || !got.Cut {
		t.Errorf("%d entries, cut %v, %v", len(got.Entries), got.Cut, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := read(ctx, folder, false, 1000, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("goes on after it was given up: %v", err)
	}
}

func TestPathsThatAreRefused(t *testing.T) {
	s, system, folder := fake(t)
	system.usual = []Place{{"documents", `\\nas\home\Documents`}}
	for _, path := range []string{
		"", ".", `C:`, `C:x`, `\`, `\Windows`, `Windows`, `C:\Windows\..`, `C:\Windows\..\Users`, `C:\Windows\`, `C:/Windows`, `C:\\Windows`,
		`\\server\share`, `\\server\share\folder`, `\\nas\home`, `\\nas\home\Documents2`, `\\nas\home\Documents\..\x`,
		`\\?\C:\Windows`, `\\.\C:`, `\\.\PhysicalDrive0`, `\\.\pipe\x`, `\??\C:\`, `\\?\UNC\server\share`,
		`C:\a.txt:stream`, `C:\a::$DATA`, `C:\NUL`, `C:\a\COM1`, `C:\CONIN$`, "C:\\a\x00b", `C:\*`, `C:\a?`, `file:///C:/`, `http://nas/`, `shell:startup`,
	} {
		if _, err := s.validate(path); err == nil {
			t.Errorf("accepted %q", path)
		}
		if got := s.list(t.Context(), path, false, false).Status; got != Failed {
			t.Errorf("list(%q) = %s", path, got)
		}
		if got := s.check(t.Context(), path); got != Failed {
			t.Errorf("check(%q) = %s", path, got)
		}
		if got := s.drive(t.Context(), path).Status; got != Failed {
			t.Errorf("drive(%q) = %s", path, got)
		}
	}
	if got := s.drive(t.Context(), folder).Status; got != Failed {
		t.Errorf("a folder was taken for a drive: %s", got)
	}
	for path, want := range map[string]string{
		`C:\`: "C:", `c:\Users`: "C:", `D:\Été 2024 [1080p]\a.b`: "D:",
		`\\nas\home\Documents`: `\\NAS\HOME`, `\\NAS\home\documents\Impôts`: `\\NAS\HOME`,
	} {
		if volume, err := s.validate(path); err != nil || volume != want {
			t.Errorf("validate(%q) = %q, %v", path, volume, err)
		}
	}
}

func TestWhatIsNotThere(t *testing.T) {
	s, system, folder := fake(t)
	missing := filepath.Join(folder, "gone")
	if got := s.list(t.Context(), missing, false, false); got.Status != Gone || got.Entries == nil {
		t.Errorf("missing folder = %+v", got)
	}
	if got := s.check(t.Context(), missing); got != Gone {
		t.Errorf("missing folder = %s", got)
	}
	if got := s.check(t.Context(), folder); got != Ready {
		t.Errorf("the folder = %s", got)
	}
	file := filepath.Join(folder, "a.txt")
	write(t, file, 1)
	if got := s.list(t.Context(), file, false, false); got.Status == Ready || len(got.Entries) != 0 {
		t.Errorf("a file was listed: %+v", got)
	}
	// Pulled out: whatever the error, the disk is what is missing.
	system.list = nil
	if a, b, c := s.list(t.Context(), folder, false, false).Status, s.check(t.Context(), folder), s.drive(t.Context(), `X:\`).Status; a != Unplugged || b != Unplugged || c != Unplugged {
		t.Errorf("unplugged = %s, %s, %s", a, b, c)
	}
	if got := s.statusOf("X:", windows.ERROR_GEN_FAILURE); got != Unplugged {
		t.Errorf("failing disk that left = %s", got)
	}
}

func TestErrorsOfWindows(t *testing.T) {
	s, _, _ := fake(t)
	for code, want := range map[error]Status{
		nil:                                             Ready,
		windows.ERROR_ACCESS_DENIED:                     Denied,
		windows.ERROR_PATH_NOT_FOUND:                    Gone,
		windows.ERROR_NOT_READY:                         Unplugged,
		windows.ERROR_BAD_NETPATH:                       Unreachable,
		windows.ERROR_CRC:                               Failed,
		context.DeadlineExceeded:                        Slow,
		&os.PathError{Err: os.ErrClosed}:                Failed,
		&os.PathError{Err: windows.ERROR_ACCESS_DENIED}: Denied,
	} {
		if got := s.statusOf("X:", code); got != want {
			t.Errorf("%v = %s, not %s", code, got, want)
		}
	}
}

// A disk that never answers keeps neither the page nor the memory of the launcher.
func TestDiskThatDoesNotAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stuck := make(chan struct{})
		s := newService(&fakeSystem{
			list: []Drive{{`X:\`, "network"}, {`Y:\`, "fixed"}},
			answer: func(root string) (Volume, error) {
				if root == `X:\` {
					<-stuck
				}
				return Volume{Label: "Films", Total: 10, Free: 4}, nil
			},
		})
		start := time.Now()
		for range maxWaiting {
			if got := s.drive(t.Context(), `X:\`).Status; got != Slow {
				t.Errorf("stuck = %s", got)
			}
		}
		if waited := time.Since(start); waited != maxWaiting*driveTime {
			t.Errorf("waited %s", waited)
		}
		if got := s.drive(t.Context(), `X:\`).Status; got != Slow || time.Since(start) != maxWaiting*driveTime {
			t.Errorf("one more request waits: %s", got)
		}
		if got := s.drive(t.Context(), `Y:\`); got != (Volume{Ready, "Films", 10, 4}) {
			t.Errorf("the other disk = %+v", got)
		}
		close(stuck)
		synctest.Wait()
		got := s.drive(t.Context(), `X:\`).Status
		synctest.Wait()
		s.mu.Lock()
		defer s.mu.Unlock()
		if got != Ready || len(s.waiting) != 0 {
			t.Errorf("answers again = %s, %v", got, s.waiting)
		}
	})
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

func TestFavourites(t *testing.T) {
	saved := module.Settings(&Settings{})
	h := &hosted{
		service: newService(&fakeSystem{list: []Drive{{`E:\`, "removable"}}}),
		host:    module.Host{Settings: func() module.Settings { return saved }, Save: func(s module.Settings) { saved = s }},
	}
	set := func(path string, on bool) []string {
		t.Helper()
		argument, err := json.Marshal(map[string]any{"path": path, "on": on})
		if err != nil {
			t.Fatal(err)
		}
		got, err := h.Call(t.Context(), "favourite", argument)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if err := saved.Validate(); err != nil {
			t.Errorf("saved what cannot be read again: %v", err)
		}
		return got.(Start).Favourites
	}
	if got := h.start(false).Favourites; got == nil || len(got) != 0 {
		t.Errorf("none = %v", got)
	}
	set(`E:\Films`, true)
	before := saved
	set(`E:\Séries`, true)
	if got := set(`e:\films`, true); !slices.Equal(got, []string{`E:\Films`, `E:\Séries`}) {
		t.Errorf("favourites = %q", got)
	}
	if len(before.(*Settings).Favourites) != 1 {
		t.Error("the settings that the core shares were changed")
	}
	h.service.system.(*fakeSystem).list = nil // its drive is away
	if got := set(`E:\Films`, false); !slices.Equal(got, []string{`E:\Séries`}) {
		t.Errorf("left = %q", got)
	}
	for _, path := range []string{`\\server\share\x`, `E:\..`, `E:`, `\\.\pipe\x`, ``} {
		if _, err := h.favourite(path, true); err == nil {
			t.Errorf("accepted %q", path)
		}
	}
	for i := range maxFavourites - 1 {
		set(`E:\`+time.Duration(i).String(), true)
	}
	if _, err := h.favourite(`E:\more`, true); err == nil {
		t.Error("no end to the favourites")
	}
	for _, path := range []string{`Films`, `\\.\C:`, `\\?\C:\x`, `C:\a:b`} {
		if (&Settings{Favourites: []string{path}}).Validate() == nil {
			t.Errorf("settings accept %q", path)
		}
	}
}

func TestModule(t *testing.T) {
	saved := module.Settings(&Settings{})
	h := Module.New(module.Host{Log: slog.New(slog.DiscardHandler), Changed: func() {}, Settings: func() module.Settings { return saved }, Save: func(s module.Settings) { saved = s }})
	if tool := h.Tool("fr"); tool.Name != "" {
		t.Errorf("the assistant may ask for %q", tool.Name)
	}
	argument, err := json.Marshal(map[string]any{"path": t.TempDir(), "hidden": false})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := h.Call(t.Context(), "list", argument); err != nil || got.(Listing).Status != Ready {
		t.Errorf("list = %+v, %v", got, err)
	}
	if got, err := h.Call(t.Context(), "check", argument); err != nil || got != Ready {
		t.Errorf("check = %+v, %v", got, err)
	}
	for _, method := range []string{"open", "read", "offer", "room", "phone-check", "phone-favourite", "phone-phones", "phone-phone-list", ""} {
		if _, err := h.Call(t.Context(), method, nil); err == nil {
			t.Errorf("%q was accepted", method)
		}
	}
	if _, err := h.Call(t.Context(), "list", json.RawMessage(`[]`)); err == nil {
		t.Error("an argument of another shape was accepted")
	}

	// The user allows the phones first, on the TV.
	for _, method := range Module.Phone {
		if !strings.HasPrefix(method, forPhones) {
			t.Errorf("%s looks at nothing for a phone", method)
		}
		if _, err := h.Call(t.Context(), method, nil); !errors.Is(err, errPhonesOff) {
			t.Errorf("%s before that: %v", method, err)
		}
	}
	exchanger := h.(module.Exchanger)
	if _, err := exchanger.Take(t.Context(), module.Sent{}); !errors.Is(err, errPhonesOff) {
		t.Errorf("takes a file: %v", err)
	}
	if _, err := exchanger.Give(t.Context(), "x"); !errors.Is(err, errPhonesOff) {
		t.Errorf("gives a file: %v", err)
	}
	if _, err := h.(module.Watcher).Watchable(t.Context(), `C:\x.mkv`); !errors.Is(err, errPhonesOff) {
		t.Errorf("plays a file: %v", err)
	}
	if _, err := h.Call(t.Context(), "phones", json.RawMessage(`{"on":true}`)); err != nil || h.State() != (State{Phones: true}) {
		t.Errorf("state = %+v, %v", h.State(), err)
	}
	// AppData is not for phones: it holds passwords and sessions.
	argument, err = json.Marshal(map[string]string{"path": os.Getenv("APPDATA")})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := h.Call(t.Context(), "phone-list", argument); err != nil || got.(Listing).Status != Denied {
		t.Errorf("AppData = %+v, %v", got, err)
	}

	// Nor to play, whatever its name. Elsewhere, only videos are.
	hidden := filepath.Join(os.Getenv("APPDATA"), "a.mkv")
	film, text := filepath.Join(t.TempDir(), "film.mkv"), filepath.Join(t.TempDir(), "a.txt")
	write(t, film, 1)
	write(t, text, 1)
	for path, plays := range map[string]bool{hidden: false, text: false, `relative.mkv`: false, `\\server\share\a.mkv`: false, filepath.Dir(text): false} {
		if refusal, err := h.(module.Watcher).Watchable(t.Context(), path); err != nil || (refusal == "") != plays {
			t.Errorf("%s: %q, %v", path, refusal, err)
		}
	}
}

// The real disks of the PC that runs the tests, only read.
func TestWindows(t *testing.T) {
	h := Module.New(module.Host{Log: slog.New(slog.DiscardHandler), Settings: Module.Settings})
	got, err := h.Call(t.Context(), "start", nil)
	if err != nil {
		t.Fatal(err)
	}
	start := got.(Start)
	system := filepath.VolumeName(os.Getenv("SystemRoot")) + `\`
	if !slices.Contains(start.Drives, Drive{system, "fixed"}) || len(start.Places) != 6 {
		t.Fatalf("start = %+v", start)
	}
	s := newService(windowsSystem{})
	if v := s.drive(t.Context(), system); v.Status != Ready || v.Total == 0 || v.Free == 0 || v.Free > v.Total {
		t.Errorf("volume = %+v", v)
	}
	listing := s.list(t.Context(), system, false, false)
	windowsFolder := func(e Entry) bool {
		return strings.EqualFold(e.Name, filepath.Base(os.Getenv("SystemRoot"))) && e.Kind == Folder
	}
	if listing.Status != Ready || !slices.ContainsFunc(listing.Entries, windowsFolder) || listing.Hidden == 0 {
		t.Errorf("%s, %d entries, %d hidden", listing.Status, len(listing.Entries), listing.Hidden)
	}
	for _, place := range start.Places {
		if _, err := s.validate(place.Path); err != nil {
			t.Errorf("%s: %v", place.ID, err)
		}
	}
}
