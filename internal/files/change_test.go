package files

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"
	"time"

	"tivilauncher/internal/module"
)

// The tests delete through fakeSystem only, which refuses whatever is not in their own
// folder. What must stay is only asked about: a mistake there would lose real files.

func folder(t *testing.T, parts ...string) string {
	t.Helper()
	path := filepath.Join(parts...)
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func names(t *testing.T, path string) []string {
	t.Helper()
	items, err := os.ReadDir(path)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, item := range items {
		names = append(names, item.Name())
	}
	return names
}

func TestRename(t *testing.T) {
	s, _, dir := fake(t)
	write(t, filepath.Join(dir, "a.txt"), 1)
	write(t, filepath.Join(dir, "b.txt"), 2)
	path := filepath.Join(dir, "a.txt")
	for name, want := range map[string]Status{
		"b.txt": Exists, "B.TXT": Exists, "": BadName, "..": BadName, `x\y`: BadName, "x/y": BadName, "a:b": BadName, "CON": BadName,
		"end.": BadName, "end ": BadName, " start": BadName, "que?": BadName, "a\nb": BadName, "Desktop.ini": BadName, strings.Repeat("é", 256): BadName,
	} {
		if got := s.rename(t.Context(), path, name, false); got != want {
			t.Errorf("%q: %s", name, got)
		}
	}
	if got := names(t, dir); !slices.Equal(got, []string{"a.txt", "b.txt"}) {
		t.Fatalf("left %q", got)
	}
	// Only the capitals, then another name.
	for _, name := range []string{"A.txt", "Été à 5 €.txt"} {
		if got := s.rename(t.Context(), path, name, false); got != Ready || !slices.Contains(names(t, dir), name) {
			t.Errorf("%s: %s, %q", name, got, names(t, dir))
		}
		path = filepath.Join(dir, name)
	}
	if got := s.rename(t.Context(), filepath.Join(dir, "x"), "y", false); got != Gone {
		t.Errorf("missing: %s", got)
	}
}

func TestDelete(t *testing.T) {
	s, system, dir := fake(t)
	inside := folder(t, dir, "Série", "Saison 1")
	write(t, filepath.Join(inside, "1.mkv"), 1)
	write(t, filepath.Join(dir, "a.txt"), 1)
	if got := s.remove(t.Context(), filepath.Join(dir, "a.txt"), false, false); got != Ready || !slices.Equal(system.binned, []string{"a.txt"}) {
		t.Errorf("%s, in the bin: %q", got, system.binned)
	}
	// Nothing is lost before the user says so.
	system.noBin = true
	series := filepath.Join(dir, "Série")
	if got := s.remove(t.Context(), series, false, false); got != Permanent || len(names(t, inside)) != 1 {
		t.Errorf("without a bin: %s", got)
	}
	if got := s.remove(t.Context(), series, true, false); got != Ready || len(names(t, dir)) != 0 {
		t.Errorf("for good: %s, left %q", got, names(t, dir))
	}
	if got := s.remove(t.Context(), series, true, false); got != Gone {
		t.Errorf("twice: %s", got)
	}
}

func TestWhatMustStay(t *testing.T) {
	s, system, dir := fake(t)
	windows, videos := folder(t, dir, "Windows"), folder(t, dir, "camille", "Videos")
	system.closed = []string{windows}
	system.usual = []Place{{"videos", videos}}
	write(t, filepath.Join(windows, "x.dll"), 1)
	write(t, filepath.Join(videos, "x.mkv"), 1)
	write(t, filepath.Join(dir, "pagefile.sys"), 1)
	hide(t, filepath.Join(dir, "pagefile.sys"), syscall.FILE_ATTRIBUTE_SYSTEM)
	for _, path := range []string{
		filepath.VolumeName(dir) + `\`, windows, strings.ToUpper(windows), filepath.Join(windows, "x.dll"), videos, filepath.Dir(videos), dir, filepath.Join(dir, "pagefile.sys"),
	} {
		if err := s.changeable(path); !errors.Is(err, errProtected) {
			t.Errorf("%s could be changed: %v", path, err)
		}
	}
	if err := s.changeable(filepath.Join(videos, "x.mkv")); err != nil {
		t.Errorf("a video: %v", err)
	}
	// The paths of this PC. Nothing is opened there.
	real := newService(windowsSystem{})
	kept := append(windowsSystem{}.private(), windowsSystem{}.anchors()...)
	for _, place := range (windowsSystem{}).places() {
		kept = append(kept, place.Path)
	}
	if len(kept) < 14 {
		t.Errorf("Windows tells %d folders", len(kept))
	}
	for _, path := range append(kept, os.Getenv("SystemRoot")+`\System32\kernel32.dll`, os.Getenv("SystemDrive")+`\Users`, os.Getenv("SystemDrive")+`\`, os.Getenv("APPDATA")+`\x`) {
		if !real.mustStay(path) {
			t.Errorf("%s could be changed", path)
		}
	}
}

func TestInUse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.txt")
	write(t, path, 1)
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := syscall.CreateFile(name, syscall.GENERIC_READ, 0, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = syscall.CloseHandle(handle) }()
	if got := statusOfChange(held(path)); got != InUse {
		t.Errorf("status = %s", got)
	}
}

// junction leads to a folder, as a symbolic link does, but without an administrator.
func junction(t *testing.T, folder, link string) {
	t.Helper()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, folder).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

// Windows may name a private folder by a link or by a short name.
func TestPrivateBehindLink(t *testing.T) {
	s, system, dir := fake(t)
	moved := folder(t, dir, "moved")
	secret := folder(t, moved, "secret")
	write(t, filepath.Join(secret, "token"), 3)
	link := filepath.Join(dir, "link")
	junction(t, moved, link)
	system.closed = []string{filepath.Join(link, "secret")}
	for _, path := range []string{secret, filepath.Join(secret, "token"), filepath.Join(link, "secret", "token")} {
		if err := s.visible(path); err == nil {
			t.Errorf("shows %s", path)
		}
		if err := s.changeable(path); err == nil {
			t.Errorf("changes %s", path)
		}
	}
	if err := s.visible(moved); err != nil {
		t.Errorf("hides what is beside: %v", err)
	}
}

func TestWhatPhonesSee(t *testing.T) {
	s, system, dir := fake(t)
	secret := folder(t, dir, "secret")
	system.closed = []string{secret}
	write(t, filepath.Join(secret, "token"), 3)
	hiddenFolder := folder(t, dir, "caché")
	write(t, filepath.Join(hiddenFolder, "x.txt"), 1)
	hide(t, hiddenFolder, syscall.FILE_ATTRIBUTE_HIDDEN)
	write(t, filepath.Join(folder(t, dir, ".ssh"), "id"), 1)
	write(t, filepath.Join(dir, "photo.jpg"), 5)
	write(t, filepath.Join(dir, partial+"1.part"), 5)
	link := filepath.Join(dir, "lien")
	junction(t, secret, link)

	listing := s.listForPhone(t.Context(), dir)
	var seen []string
	for _, entry := range listing.Entries {
		seen = append(seen, entry.Name)
	}
	slices.Sort(seen)
	want := []string{"lien", "photo.jpg", "secret"}
	if listing.Status != Ready || listing.Hidden != 0 || !slices.Equal(seen, want) {
		t.Errorf("listing = %+v", listing)
	}
	refused := []string{secret, filepath.Join(secret, "token"), hiddenFolder, filepath.Join(hiddenFolder, "x.txt"), filepath.Join(dir, ".ssh", "id"),
		link, filepath.Join(link, "token")}
	for _, path := range refused {
		// Every other method for phones starts with this.
		if err := s.visible(path); err == nil {
			t.Errorf("shows %s", path)
		}
		if got := s.offer(t.Context(), path); got.Status == Ready || got.Ticket != "" {
			t.Errorf("gives %s", path)
		}
		if got := s.listForPhone(t.Context(), path); got.Status != Denied || len(got.Entries) > 0 {
			t.Errorf("lists %s: %+v", path, got)
		}
		if got := s.rename(t.Context(), path, "y", true); got == Ready {
			t.Errorf("renames %s", path)
		}
		if got := s.remove(t.Context(), path, false, true); got == Ready {
			t.Errorf("deletes %s", path)
		}
		if got := s.room(t.Context(), path, "y", 1); got == Ready {
			t.Errorf("writes in %s", path)
		}
	}
	if got := s.offer(t.Context(), `\\server\share\x`); got.Status != Failed {
		t.Errorf("a server = %+v", got)
	}

	offer := s.offer(t.Context(), filepath.Join(dir, "photo.jpg"))
	file, err := s.give(t.Context(), offer.Ticket)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := io.ReadAll(file); err != nil || len(data) != 5 {
		t.Errorf("read %d, %v", len(data), err)
	}
	_ = file.Close()
	// It is looked at again: it may have become private since.
	system.closed = append(system.closed, dir)
	if _, err := s.give(t.Context(), offer.Ticket); err == nil {
		t.Error("gives what has become private")
	}
	system.closed = nil
	folderOffer := s.offer(t.Context(), dir)
	for _, id := range []string{"", "x", folderOffer.Ticket} {
		if _, err := s.give(t.Context(), id); err == nil {
			t.Errorf("gives %q", id)
		}
	}
	for range 2 * maxTickets {
		s.offer(t.Context(), filepath.Join(dir, "photo.jpg"))
	}
	if len(s.tickets) > maxTickets {
		t.Errorf("%d tickets", len(s.tickets))
	}
}

func TestTake(t *testing.T) {
	s, _, dir := fake(t)
	when := time.Date(2025, 7, 8, 9, 10, 11, 0, time.UTC)
	sent := func(name, data string) module.Sent {
		return module.Sent{Folder: dir, Name: name, Size: int64(len(data)), Modified: when, Body: strings.NewReader(data)}
	}
	for i, want := range []string{"IMG 1.jpg", "IMG 1 (2).jpg", "IMG 1 (3).jpg"} {
		name, status, err := s.take(t.Context(), sent("IMG 1.jpg", strings.Repeat("x", i)))
		if name != want || status != Ready || err != nil {
			t.Fatalf("%s, %s, %v", name, status, err)
		}
		if info, err := os.Stat(filepath.Join(dir, name)); err != nil || info.Size() != int64(i) || !info.ModTime().Equal(when) {
			t.Errorf("%s = %+v, %v", name, info, err)
		}
	}
	before := names(t, dir)
	short, long, broken, huge := sent("a", "abc"), sent("a", "abc"), sent("a", "abc"), sent("a", "abc")
	short.Size, long.Size, huge.Size = 5, 2, 1<<60
	broken.Body = iotest.ErrReader(errors.New("the phone left"))
	for name, test := range map[string]struct {
		sent module.Sent
		want Status
	}{
		"short": {short, Failed}, "long": {long, Failed}, "broken": {broken, Failed}, "huge": {huge, Full},
		"up": {sent(`..\a`, "x"), BadName}, "stream": {sent("a:b", "x"), BadName}, "device": {sent("NUL", "x"), BadName}, "dot": {sent(".profile", "x"), BadName},
	} {
		if _, status, _ := s.take(t.Context(), test.sent); status != test.want {
			t.Errorf("%s: %s", name, status)
		}
	}
	if after := names(t, dir); !slices.Equal(before, after) {
		t.Errorf("left %q", after)
	}
}

func TestFavouritesFollow(t *testing.T) {
	saved := module.Settings(&Settings{Phones: true, Favourites: []string{`E:\Films`, `E:\Films\Noir`, `E:\Films 2`}})
	h := &hosted{host: module.Host{Log: slog.New(slog.DiscardHandler), Settings: func() module.Settings { return saved }, Save: func(s module.Settings) { saved = s }}}
	h.moved(`e:\films`, "Cinéma")
	if got := h.settings(); !got.Phones || !slices.Equal(got.Favourites, []string{`e:\Cinéma`, `e:\Cinéma\Noir`, `E:\Films 2`}) {
		t.Errorf("renamed: %+v", got)
	}
	h.moved(`E:\Cinéma`, "")
	if got := h.settings().Favourites; !slices.Equal(got, []string{`E:\Films 2`}) {
		t.Errorf("deleted: %q", got)
	}
}
