package files

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"tivilauncher/internal/module"
)

// The tests use the real Linux code, with a home folder, disks and a mount table of
// their own: nothing of the user is deleted nor put in the trash.

func folder(t *testing.T, parts ...string) string {
	t.Helper()
	path := filepath.Join(parts...)
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func write(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
		t.Fatal(err)
	}
}

func link(t *testing.T, target, path string) {
	t.Helper()
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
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

type pc struct {
	home  string
	media string // where disks are mounted
}

// plug mounts the disks that are given, and no other.
func (p pc) plug(t *testing.T, disks ...string) {
	t.Helper()
	table := "1 0 8:1 / / rw - ext4 /dev/sda1 rw\n"
	for i, disk := range disks {
		table += strconv.Itoa(i+2) + " 1 8:2 / " + strings.ReplaceAll(disk, " ", `\040`) + " rw shared:1 - vfat /dev/sdb1 rw\n"
	}
	if err := os.WriteFile(mountTable, []byte(table), 0o600); err != nil {
		t.Fatal(err)
	}
}

func setUp(t *testing.T) (*service, pc) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := pc{folder(t, base, "home"), folder(t, base, "media")}
	t.Setenv("HOME", p.home)
	for _, name := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "XDG_RUNTIME_DIR"} {
		t.Setenv(name, "")
	}
	table, roots := mountTable, mediaRoots
	mountTable, mediaRoots = filepath.Join(base, "mountinfo"), []string{p.media}
	t.Cleanup(func() { mountTable, mediaRoots = table, roots })
	p.plug(t)
	return newService(linuxSystem{}), p
}

func fake(t *testing.T) (*service, *pc, string) {
	s, p := setUp(t)
	return s, &p, p.home
}

func TestDrivesAndPlaces(t *testing.T) {
	s, p := setUp(t)
	key := folder(t, p.media, "MY KEY")
	p.plug(t, key)
	config := folder(t, p.home, ".config")
	dirs := "# comment\nXDG_VIDEOS_DIR=\"$HOME/Vidéos\"\nXDG_MUSIC_DIR=\"/data/a \\\"b\\\"\"\nXDG_DESKTOP_DIR=\"$HOME/\"\n" +
		"XDG_PICTURES_DIR=\"/\"\nXDG_DOCUMENTS_DIR=\"relative\"\nXDG_DOWNLOAD_DIR=\"$HOMEX\"\n"
	if err := os.WriteFile(filepath.Join(config, "user-dirs.dirs"), []byte(dirs), 0o600); err != nil {
		t.Fatal(err)
	}
	start := s.start()
	if !slices.Equal(start.Drives, []Drive{{p.home, "fixed"}, {key, "removable"}}) {
		t.Errorf("drives = %v", start.Drives)
	}
	want := []Place{{"videos", p.home + "/Vidéos"}, {"music", `/data/a "b"`},
		{"downloads", p.home + "/Downloads"}, {"documents", p.home + "/Documents"}}
	if !slices.Equal(start.Places, want) {
		t.Errorf("places = %v", start.Places)
	}
	if v := s.drive(t.Context(), key); v.Status != Ready || v.Label != "MY KEY" || v.Total == 0 || v.Free > v.Total {
		t.Errorf("volume = %+v", v)
	}
	if got := s.drive(t.Context(), p.home+"/Vidéos").Status; got != Failed {
		t.Errorf("a folder was taken for a drive: %s", got)
	}
	p.plug(t) // pulled out
	if a, b, c := s.list(t.Context(), key, false).Status, s.check(t.Context(), key+"/x"), s.drive(t.Context(), key).Status; a != Unplugged || b != Unplugged || c != Unplugged {
		t.Errorf("unplugged = %s, %s, %s", a, b, c)
	}
	for _, path := range []string{"", ".", "x", "/", "/etc", "/usr/bin", p.home + "/..", p.home + "/a/../b", p.home + "/", "//" + p.home, p.home + "x", "/a\x00"} {
		if got := s.list(t.Context(), path, false).Status; got != Failed {
			t.Errorf("list(%q) = %s", path, got)
		}
	}
}

func TestMountTable(t *testing.T) {
	got := parseMounts(strings.NewReader("36 35 98:0 /mnt1 /media/u/A\\040B rw,noatime master:1 - ext3 /dev/root rw\n" +
		"37 35 0:1 / /mnt/nas rw - nfs4 nas:/x rw\n38 35 0:2 / /run/media/u/cd ro - iso9660 /dev/sr0 ro\n" +
		"39 35 0:3 / /home rw - ext4 /dev/sda2 rw\nbroken\n40 35 0:4 / /media rw - tmpfs none rw\n"))
	var drives []Drive
	for _, m := range got {
		if d, ok := driveOf(m); ok {
			drives = append(drives, d)
		}
	}
	want := []Drive{{"/media/u/A B", "removable"}, {"/mnt/nas", "network"}, {"/run/media/u/cd", "optical"}}
	if !slices.Equal(drives, want) || len(got) != 5 {
		t.Errorf("%d mounts, drives %v", len(got), drives)
	}
}

func TestList(t *testing.T) {
	s, p := setUp(t)
	dir := folder(t, p.home, "Videos")
	write(t, filepath.Join(dir, "Film.MKV"), 300)
	write(t, filepath.Join(dir, ".secret"), 1)
	folder(t, dir, "$RECYCLE.BIN")
	folder(t, dir, "Série.mkv")
	link(t, dir, filepath.Join(dir, "to-folder"))
	link(t, "/etc/passwd", filepath.Join(dir, "to-file.txt"))
	if err := unix.Mkfifo(filepath.Join(dir, "pipe"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := s.list(t.Context(), dir, false)
	kinds := map[string]Kind{}
	for _, e := range got.Entries {
		kinds[e.Name] = e.Kind
		if e.Name == "to-file.txt" && e.Size != 0 {
			t.Errorf("tells of the target of a link: %+v", e)
		}
		if e.Name == "Film.MKV" && e.Size != 300 {
			t.Errorf("film = %+v", e)
		}
	}
	if got.Status != Ready || got.Hidden != 3 || len(kinds) != 4 || kinds["to-folder"] != Folder || kinds["Série.mkv"] != Folder || kinds["Film.MKV"] != Video {
		t.Errorf("listing = %+v", got)
	}
}

// Nothing leads a phone out of what is shared, nor to what is private.
func TestWhatPhonesSee(t *testing.T) {
	s, p := setUp(t)
	dir := folder(t, p.home, "Videos")
	config := folder(t, p.home, ".config")
	write(t, filepath.Join(config, "token"), 3)
	outside := folder(t, filepath.Dir(p.home), "outside")
	write(t, filepath.Join(outside, "other.mkv"), 3)
	hidden := folder(t, dir, ".hidden")
	write(t, filepath.Join(hidden, "x.txt"), 1)
	write(t, filepath.Join(dir, "photo.jpg"), 5)
	link(t, config, filepath.Join(dir, "to-config"))
	link(t, "/etc", filepath.Join(dir, "to-etc"))
	link(t, "/", filepath.Join(dir, "to-root"))
	link(t, outside, filepath.Join(dir, "to-outside"))
	link(t, hidden, filepath.Join(dir, "to-hidden"))
	link(t, filepath.Join(config, "token"), filepath.Join(dir, "to-token"))
	if err := unix.Mkfifo(filepath.Join(dir, "pipe"), 0o600); err != nil {
		t.Fatal(err)
	}
	refused := []string{config, filepath.Join(config, "token"), hidden, filepath.Join(hidden, "x.txt"), filepath.Join(dir, "pipe"),
		filepath.Join(dir, "to-config"), filepath.Join(dir, "to-config", "token"), filepath.Join(dir, "to-token"),
		filepath.Join(dir, "to-etc"), filepath.Join(dir, "to-etc", "passwd"), filepath.Join(dir, "to-root", "etc"),
		filepath.Join(dir, "to-root", strings.TrimPrefix(outside, "/")), filepath.Join(dir, "to-outside"),
		filepath.Join(dir, "to-outside", "other.mkv"), filepath.Join(dir, "to-hidden", "x.txt")}
	for _, path := range refused {
		if err := s.visible(path); err == nil {
			t.Errorf("shows %s", path)
		}
		if got := s.offer(t.Context(), path); got.Status == Ready || got.Ticket != "" {
			t.Errorf("gives %s", path)
		}
		if got := s.listForPhone(t.Context(), path); got.Status == Ready || len(got.Entries) > 0 {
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
		sent := module.Sent{Folder: path, Name: "y", Size: 1, Body: strings.NewReader("x")}
		if _, got, _ := s.take(t.Context(), sent); got == Ready {
			t.Errorf("takes into %s", path)
		}
	}
	if got := names(t, outside); !slices.Equal(got, []string{"other.mkv"}) {
		t.Errorf("outside: %q", got)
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
	// It is looked at again: a link may have taken its place since.
	for _, target := range []string{filepath.Join(config, "token"), "/etc/passwd", filepath.Join(outside, "other.mkv"), filepath.Join(dir, "pipe")} {
		_ = os.Remove(filepath.Join(dir, "photo.jpg"))
		link(t, target, filepath.Join(dir, "photo.jpg"))
		if file, err := s.give(t.Context(), offer.Ticket); err == nil {
			_ = file.Close()
			t.Errorf("gives %s", target)
		}
	}
}

func TestRename(t *testing.T) {
	s, p := setUp(t)
	write(t, filepath.Join(p.home, "a.txt"), 1)
	write(t, filepath.Join(p.home, "b.txt"), 2)
	path := filepath.Join(p.home, "a.txt")
	for name, want := range map[string]Status{
		"b.txt": Exists, "": BadName, "..": BadName, ".": BadName, `x\y`: BadName, "x/y": BadName, "../x": BadName,
		"end ": BadName, " start": BadName, "a\nb": BadName, strings.Repeat("é", 128): BadName,
	} {
		if got := s.rename(t.Context(), path, name, false); got != want {
			t.Errorf("%q: %s", name, got)
		}
	}
	// Capitals make another name.
	for _, name := range []string{"B.TXT", "Été à 5 € ?.txt"} {
		if got := s.rename(t.Context(), path, name, false); got != Ready || !slices.Contains(names(t, p.home), name) {
			t.Errorf("%s: %s, %q", name, got, names(t, p.home))
		}
		path = filepath.Join(p.home, name)
	}
	if got := s.rename(t.Context(), filepath.Join(p.home, "x"), "y", false); got != Gone {
		t.Errorf("missing: %s", got)
	}
	// A link is renamed, not what it leads to.
	link(t, filepath.Join(p.home, "b.txt"), filepath.Join(p.home, "l"))
	if got := s.rename(t.Context(), filepath.Join(p.home, "l"), "m", false); got != Ready || !slices.Contains(names(t, p.home), "b.txt") {
		t.Errorf("link: %s, %q", got, names(t, p.home))
	}
}

func TestWhatMustStay(t *testing.T) {
	s, p := setUp(t)
	videos := folder(t, p.home, "Videos")
	config := folder(t, p.home, ".config")
	write(t, filepath.Join(config, "x"), 1)
	holder := folder(t, p.home, "holder")
	mounted := folder(t, holder, "disk")
	link(t, config, filepath.Join(p.home, "to-config"))
	p.plug(t, mounted)
	for _, path := range []string{"/", "/etc", "/etc/passwd", "/usr", p.home, filepath.Dir(p.home), videos, config,
		filepath.Join(config, "x"), filepath.Join(p.home, "to-config", "x"), holder, mounted} {
		if err := s.changeable(path); err == nil {
			t.Errorf("%s could be changed", path)
		}
	}
	for _, path := range []string{holder, filepath.Join(p.home, "to-config", "x")} {
		if got := s.remove(t.Context(), path, true, false); got != Protected {
			t.Errorf("delete %s = %s", path, got)
		}
	}
	write(t, filepath.Join(videos, "x.mkv"), 1)
	if err := s.changeable(filepath.Join(videos, "x.mkv")); err != nil {
		t.Errorf("a video: %v", err)
	}
}

func TestTrash(t *testing.T) {
	s, p := setUp(t)
	trash := filepath.Join(p.home, ".local/share/Trash")
	dir := folder(t, p.home, "Videos")
	for range 2 {
		write(t, filepath.Join(dir, "Été 100%.txt"), 1)
		if got := s.remove(t.Context(), filepath.Join(dir, "Été 100%.txt"), false, false); got != Ready {
			t.Fatal(got)
		}
	}
	if got := names(t, filepath.Join(trash, "files")); !slices.Equal(got, []string{"Été 100% 2.txt", "Été 100%.txt"}) {
		t.Errorf("in the trash: %q", got)
	}
	info, err := os.ReadFile(filepath.Join(trash, "info", "Été 100% 2.txt.trashinfo"))
	lines := strings.Split(string(info), "\n")
	if err != nil || len(lines) != 4 || lines[0] != "[Trash Info]" || lines[1] != "Path="+dir+"/%C3%89t%C3%A9%20100%25.txt" {
		t.Errorf("info = %q, %v", info, err)
	}
	if _, err := time.Parse("DeletionDate=2006-01-02T15:04:05", lines[2]); err != nil {
		t.Error(err)
	}
	// A link goes, what it leads to stays.
	target := folder(t, p.home, "kept")
	write(t, filepath.Join(target, "a"), 1)
	link(t, target, filepath.Join(dir, "link"))
	if got := s.remove(t.Context(), filepath.Join(dir, "link"), false, false); got != Ready || len(names(t, target)) != 1 {
		t.Errorf("link: %s", got)
	}
	long := filepath.Join(dir, strings.Repeat("é", 127))
	write(t, long, 1)
	if got := s.remove(t.Context(), long, false, false); got != Ready {
		t.Errorf("long name: %s", got)
	}
	if got := s.remove(t.Context(), dir+"/gone", false, false); got != Gone {
		t.Errorf("twice: %s", got)
	}
	// A trash that leads elsewhere is none: nothing is lost before the user says so.
	if err := os.RemoveAll(filepath.Join(trash, "files")); err != nil {
		t.Fatal(err)
	}
	link(t, target, filepath.Join(trash, "files"))
	folder(t, dir, "Série", "Saison 1")
	link(t, target, filepath.Join(dir, "Série", "out"))
	series := filepath.Join(dir, "Série")
	if got := s.remove(t.Context(), series, false, false); got != Permanent || len(names(t, target)) != 1 {
		t.Errorf("without a trash: %s", got)
	}
	// For good, the links of a folder are deleted, not followed.
	if got := s.remove(t.Context(), series, true, false); got != Ready || len(names(t, dir)) != 0 || len(names(t, target)) != 1 {
		t.Errorf("for good: %s, left %q", got, names(t, dir))
	}
}

func TestTrashOfAnotherDisk(t *testing.T) {
	_, p := setUp(t)
	top := folder(t, p.media, "disk")
	on, err := device(top)
	if err != nil {
		t.Fatal(err)
	}
	uid := strconv.Itoa(os.Getuid())
	own := filepath.Join(top, ".Trash-"+uid)
	if got, err := volumeTrash(top, on); got != own || err != nil {
		t.Errorf("trash = %s, %v", got, err)
	}
	// A shared one counts only with its sticky bit, and never a link.
	shared := folder(t, top, ".Trash")
	if got, _ := volumeTrash(top, on); got != own {
		t.Errorf("without the sticky bit: %s", got)
	}
	if err := os.Chmod(shared, 0o777|os.ModeSticky); err != nil {
		t.Fatal(err)
	}
	if got, _ := volumeTrash(top, on); got != filepath.Join(shared, uid) {
		t.Errorf("shared: %s", got)
	}
	for _, path := range []string{shared, own} {
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
		link(t, p.home, path)
	}
	if got, err := volumeTrash(top, on); got != "" || err != nil {
		t.Errorf("through a link: %s, %v", got, err)
	}
}

// Really another device: /dev/shm, with the real mount table.
func TestTrashAcrossDevices(t *testing.T) {
	s, p := setUp(t)
	mountTable = "/proc/self/mountinfo"
	disk, err := os.MkdirTemp("/dev/shm", "tivilauncher-test-*")
	if err != nil {
		t.Skip(err)
	}
	defer func() { _ = os.RemoveAll(disk) }()
	one, errOne := device(disk)
	two, errTwo := device(p.home)
	if errOne != nil || errTwo != nil || one == two {
		t.Skip("the same device")
	}
	name := filepath.Base(disk) + ".txt"
	write(t, filepath.Join(disk, name), 1)
	own := "/dev/shm/.Trash-" + strconv.Itoa(os.Getuid())
	_, before := os.Lstat(own)
	info := filepath.Join(own, "info", name+".trashinfo")
	defer func() { // only what the test made
		_ = os.Remove(filepath.Join(own, "files", name))
		_ = os.Remove(info)
		if before != nil {
			_ = os.Remove(filepath.Join(own, "files"))
			_ = os.Remove(filepath.Join(own, "info"))
			_ = os.Remove(own)
		}
	}()
	if lost, err := s.system.recycle(filepath.Join(disk, name)); lost || err != nil {
		t.Fatalf("lost %v, %v", lost, err)
	}
	data, err := os.ReadFile(info)
	if want := "Path=" + filepath.Base(disk) + "/" + name + "\n"; err != nil || !strings.Contains(string(data), want) {
		t.Errorf("info = %q, %v", data, err)
	}
}

func TestTake(t *testing.T) {
	s, p := setUp(t)
	for i, want := range []string{"IMG.jpg", "IMG (2).jpg"} {
		sent := module.Sent{Folder: p.home, Name: "IMG.jpg", Size: int64(i), Body: strings.NewReader(strings.Repeat("x", i))}
		name, status, err := s.take(t.Context(), sent)
		if name != want || status != Ready || err != nil {
			t.Fatalf("%s, %s, %v", name, status, err)
		}
	}
	for name, sent := range map[string]module.Sent{
		"short": {Folder: p.home, Name: "a", Size: 5, Body: strings.NewReader("abc")},
		"huge":  {Folder: p.home, Name: "a", Size: 1 << 60, Body: strings.NewReader("")},
		"up":    {Folder: p.home, Name: "../a", Size: 0, Body: strings.NewReader("")},
		"dot":   {Folder: p.home, Name: ".profile", Size: 0, Body: strings.NewReader("")},
	} {
		if _, status, _ := s.take(t.Context(), sent); status == Ready {
			t.Errorf("%s was taken", name)
		}
	}
	if got := names(t, p.home); !slices.Equal(got, []string{"IMG (2).jpg", "IMG.jpg"}) {
		t.Errorf("left %q", got)
	}
}

func TestModuleOnLinux(t *testing.T) {
	_, p := setUp(t)
	saved := module.Settings(&Settings{Phones: true, Favourites: []string{p.home + "/Films", p.home + "/films"}})
	h := Module.New(module.Host{Log: slog.New(slog.DiscardHandler), Changed: func() {}, Settings: func() module.Settings { return saved }, Save: func(s module.Settings) { saved = s }}).(*hosted)
	h.moved(p.home+"/Films", "Cinéma")
	if got := h.settings().Favourites; !slices.Equal(got, []string{p.home + "/Cinéma", p.home + "/films"}) {
		t.Errorf("renamed: %q", got)
	}
	if err := saved.Validate(); err != nil {
		t.Error(err)
	}
	film := filepath.Join(p.home, "a.mkv")
	write(t, film, 1)
	for path, plays := range map[string]bool{film: true, "/etc/a.mkv": false, "relative.mkv": false, p.home: false} {
		if refusal, err := h.Watchable(t.Context(), path); err != nil || (refusal == "") != plays {
			t.Errorf("%s: %q, %v", path, refusal, err)
		}
	}
}
