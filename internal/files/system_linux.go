package files

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"tivilauncher/internal/folders"
)

// linuxSystem has the home folder of the user and what is mounted where removable
// disks and the disks of the user go. The rest of the system is not a drive.
type linuxSystem struct{}

func newSystem() system { return linuxSystem{} }

// Attributes of a file that keep it from the phones, and from being changed: a name
// that starts with a dot, and what is neither a file, a folder nor a link.
const (
	attrHidden uint32 = 1 << iota
	attrSystem
)

// The disks that the user plugs in or mounts are under these. /mnt may be one itself.
var mediaRoots = []string{"/media", "/run/media", "/mnt"}

var mountTable = "/proc/self/mountinfo" // replaced by the tests

type mount struct{ path, kind string }

// mounts only reads what the kernel keeps: it never waits for a disk.
func mounts() []mount {
	file, err := os.Open(mountTable)
	if err != nil {
		return nil
	}
	defer file.Close()
	return parseMounts(file)
}

func parseMounts(r io.Reader) (list []mount) {
	lines := bufio.NewScanner(r)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		// id parent major:minor root point options [optional...] - type source options
		before, after, found := strings.Cut(lines.Text(), " - ")
		fields, more := strings.Fields(before), strings.Fields(after)
		if found && len(fields) > 4 && len(more) > 0 {
			list = append(list, mount{unescape(fields[4]), more[0]})
		}
	}
	return list
}

// unescape gives back the spaces and such, which the kernel writes as \040.
func unescape(s string) string {
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				out.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		out.WriteByte(s[i])
	}
	return out.String()
}

func inMedia(path string) bool {
	return slices.ContainsFunc(mediaRoots, func(root string) bool { return under(path, root) })
}

func driveOf(m mount) (Drive, bool) {
	// Not /media nor /run/media themselves, which only hold the disks.
	if !inMedia(m.path) || m.path == "/media" || m.path == "/run/media" || m.kind == "autofs" {
		return Drive{}, false
	}
	kind := "removable"
	switch m.kind {
	case "nfs", "nfs4", "cifs", "smb3", "fuse.sshfs", "davfs", "fuse.rclone":
		kind = "network"
	case "iso9660", "udf":
		kind = "optical"
	case "tmpfs", "ramfs":
		kind = "memory"
	default:
		if under(m.path, "/mnt") { // mounted by the settings of the PC
			kind = "fixed"
		}
	}
	return Drive{m.path, kind}, true
}

func (linuxSystem) drives() []Drive {
	drives := []Drive{}
	if home, err := os.UserHomeDir(); err == nil && filepath.Clean(home) != "/" {
		drives = append(drives, Drive{filepath.Clean(home), "fixed"})
	}
	for _, m := range mounts() {
		if d, ok := driveOf(m); ok && !slices.ContainsFunc(drives, func(other Drive) bool { return other.Path == d.Path }) {
			drives = append(drives, d)
		}
	}
	return drives
}

// places are where user-dirs.dirs says, else their usual names.
func (linuxSystem) places() []Place {
	places := []Place{}
	home, err := os.UserHomeDir()
	if err != nil {
		return places
	}
	var chosen map[string]string
	if config, err := folders.Config(); err == nil {
		if data, err := os.ReadFile(filepath.Join(config, "user-dirs.dirs")); err == nil {
			chosen = userDirs(string(data), home)
		}
	}
	for _, known := range []struct{ id, key, usual string }{
		{"videos", "XDG_VIDEOS_DIR", "Videos"},
		{"pictures", "XDG_PICTURES_DIR", "Pictures"},
		{"music", "XDG_MUSIC_DIR", "Music"},
		{"downloads", "XDG_DOWNLOAD_DIR", "Downloads"},
		{"documents", "XDG_DOCUMENTS_DIR", "Documents"},
		{"desktop", "XDG_DESKTOP_DIR", "Desktop"},
	} {
		path, found := chosen[known.key]
		if !found {
			path = filepath.Join(home, known.usual)
		}
		// The home folder stands for "none"; above it would share the whole system.
		if !under(home, path) {
			places = append(places, Place{known.id, path})
		}
	}
	return places
}

// userDirs reads lines such as XDG_MUSIC_DIR="$HOME/Music".
func userDirs(text, home string) map[string]string {
	dirs := make(map[string]string)
	for line := range strings.Lines(text) {
		key, value, found := strings.Cut(strings.TrimSpace(line), "=")
		value, quoted := strings.CutPrefix(value, `"`)
		value, ended := strings.CutSuffix(value, `"`)
		if !found || !quoted || !ended {
			continue
		}
		rest, inHome := strings.CutPrefix(value, "$HOME")
		var path strings.Builder
		for i := 0; i < len(rest); i++ {
			if rest[i] == '\\' && i+1 < len(rest) {
				i++
			}
			path.WriteByte(rest[i])
		}
		switch {
		case inHome && (path.Len() == 0 || strings.HasPrefix(path.String(), "/")):
			dirs[key] = filepath.Join(home, path.String())
		case !inHome && filepath.IsAbs(path.String()):
			dirs[key] = filepath.Clean(path.String())
		}
	}
	return dirs
}

func (linuxSystem) volume(root string) (Volume, error) {
	var v Volume
	if inMedia(root) {
		v.Label = filepath.Base(root)
	}
	var s unix.Statfs_t
	if err := unix.Statfs(root, &s); err != nil {
		return v, err
	}
	v.Total, v.Free = s.Blocks*uint64(s.Frsize), s.Bavail*uint64(s.Frsize)
	return v, nil
}

// private are the folders of the system and of the programs, with all that is in
// them: passwords, sessions, and what starts by itself.
func (linuxSystem) private() []string {
	paths := []string{"/bin", "/boot", "/dev", "/etc", "/lib", "/lib32", "/lib64", "/libx32", "/opt", "/proc", "/root", "/sbin",
		"/snap", "/srv", "/sys", "/usr", "/var", "/run/credentials", "/run/secrets", "/run/systemd", "/run/user"}
	if home, err := os.UserHomeDir(); err == nil {
		// Those with a dot are hidden too, but a link must not lead there either.
		for _, name := range []string{".cache", ".config", ".local", ".ssh", ".gnupg", ".mozilla", ".var", "snap"} {
			paths = append(paths, filepath.Join(home, name))
		}
	}
	for _, name := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "XDG_RUNTIME_DIR"} {
		if path := filepath.Clean(os.Getenv(name)); filepath.IsAbs(path) && path != "/" {
			paths = append(paths, path)
		}
	}
	return paths
}

// anchors are the home folder and whatever is mounted: deleting a folder for good
// would go into the disk that is mounted in it.
func (linuxSystem) anchors() []string {
	var paths []string
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Clean(home))
	}
	for _, m := range mounts() {
		if m.path != "/" {
			paths = append(paths, m.path)
		}
	}
	return paths
}

// Folders that Windows left on a disk hide what was deleted there, and such.
var hiddenNames = []string{"$RECYCLE.BIN", "System Volume Information", "lost+found"}

func hiddenName(name string) bool {
	return strings.HasPrefix(name, ".") || slices.ContainsFunc(hiddenNames, func(h string) bool { return strings.EqualFold(h, name) })
}

func special(mode fs.FileMode) bool {
	return mode&(fs.ModeDevice|fs.ModeNamedPipe|fs.ModeSocket|fs.ModeIrregular) != 0
}

func (linuxSystem) attributes(path string) (uint32, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, err
	}
	var attributes uint32
	if path != "/" && hiddenName(filepath.Base(path)) {
		attributes |= attrHidden
	}
	if special(info.Mode()) {
		attributes |= attrSystem
	}
	return attributes, nil
}

func entryOf(folder string, info fs.FileInfo) Entry {
	entry := Entry{Name: info.Name(), Size: info.Size(), Hidden: hiddenName(info.Name()) || special(info.Mode())}
	if at := info.ModTime(); at.Year() > 1980 { // some disks do not know
		entry.Modified = at.UnixMilli()
	}
	isFolder := info.IsDir()
	if info.Mode()&fs.ModeSymlink != 0 {
		// Only whether it leads to a folder: nothing else is told of the target,
		// which a phone may not be allowed to see.
		entry.Size = 0
		target, err := os.Stat(filepath.Join(folder, info.Name()))
		isFolder = err == nil && target.IsDir()
	}
	if isFolder {
		entry.Kind, entry.Size = Folder, 0
	} else {
		entry.Kind = kindOf(entry.Name)
	}
	return entry
}

// under tells whether a path is a folder, or in it.
func under(path, folder string) bool {
	return path == folder || strings.HasPrefix(path, strings.TrimSuffix(folder, "/")+"/")
}

// samePath compares two paths as Linux does, case included.
func samePath(a, b string) bool { return a == b }

// validName also refuses what a disk of Windows would read otherwise.
func validName(name string) bool {
	return name != "" && name != "." && name != ".." && name == strings.TrimSpace(name) && len(name) <= 255 &&
		!strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || r == 0x7f || r == '/' || r == '\\' })
}

// volumeOf refuses ways up, and whatever is not a whole path written the usual way.
// The disk that holds the path is only known once mounted: see validate.
func volumeOf(path string) (string, error) {
	if path != filepath.Clean(path) || !filepath.IsAbs(path) || strings.ContainsRune(path, 0) {
		return "", errPath
	}
	return "/", nil
}

// validate accepts the drives and the usual folders, and what is under them. The
// volume is the folder that holds the path.
func (s *service) validate(path string) (volume string, err error) {
	if _, err = volumeOf(path); err != nil {
		return "", err
	}
	for _, d := range s.system.drives() {
		if len(d.Path) > len(volume) && under(path, d.Path) {
			volume = d.Path
		}
	}
	if volume != "" {
		return volume, nil
	}
	for _, place := range s.system.places() {
		if under(path, place.Path) {
			return place.Path, nil
		}
	}
	if inMedia(path) { // of a disk that is not there: see plugged
		return path, nil
	}
	return "", errPath
}

func (s *service) plugged(volume string) bool {
	return !inMedia(volume) || slices.ContainsFunc(s.system.drives(), func(d Drive) bool { return d.Path == volume })
}

// isRoot tells whether a path that was validated is a drive itself.
func isRoot(root, volume string) bool { return root == volume }

// confined keeps the phones in what is shared: a link may lead out of the drives
// and of the usual folders, to the rest of the system. It may wait for the disk.
func (s *service) confined(final string) bool {
	var shared []string
	for _, d := range s.system.drives() {
		shared = append(shared, d.Path)
	}
	for _, place := range s.system.places() {
		shared = append(shared, place.Path)
	}
	return slices.ContainsFunc(shared, func(folder string) bool {
		real, err := finalPath(folder)
		return err == nil && under(final, real)
	})
}

// finalPath is where a file or a folder really is, whatever links led to it.
func finalPath(path string) (string, error) { return filepath.EvalSymlinks(path) }

// pin gives the path to work in a folder by, and where it really is. The open folder
// stays the same one, even if a part of its path is replaced by a link meanwhile.
func pin(folder string) (at, real string, done func(), err error) {
	fd, err := unix.Open(folder, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return "", "", nil, err
	}
	done = func() { _ = unix.Close(fd) }
	at = "/proc/self/fd/" + strconv.Itoa(fd)
	if real, err = os.Readlink(at); err != nil {
		done()
		return "", "", nil, err
	}
	return at, real, done, nil
}

// openFile does not wait for the other end of a pipe.
func openFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
}

// openedPath is where an open file really is.
func openedPath(file *os.File) (string, error) {
	return os.Readlink("/proc/self/fd/" + strconv.Itoa(int(file.Fd())))
}

// freeSpace is what the user may still write in a folder.
func freeSpace(folder string) (uint64, error) {
	var s unix.Statfs_t
	err := unix.Statfs(folder, &s)
	return s.Bavail * uint64(s.Frsize), err
}

// place gives a file its name, unless something already has it. Errors are bare
// codes, without the names of the files, as on Windows.
func place(from, to string) error {
	err := unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE)
	switch {
	case errors.Is(err, unix.EEXIST):
		// On a disk that ignores capitals, the file itself may be what has the name.
		if strings.EqualFold(filepath.Base(from), filepath.Base(to)) && sameFile(from, to) {
			return unix.Rename(from, to)
		}
		return err
	case !errors.Is(err, unix.EINVAL) && !errors.Is(err, unix.ENOSYS) && !errors.Is(err, unix.ENOTSUP):
		return err
	}
	// Some file systems cannot: a second name never replaces, where there are some.
	switch err := unix.Link(from, to); {
	case err == nil:
		return unix.Unlink(from)
	case errors.Is(err, unix.EEXIST):
		return err
	}
	var there unix.Stat_t
	if err := unix.Lstat(to, &there); err == nil {
		return unix.EEXIST
	}
	return unix.Rename(from, to)
}

func sameFile(a, b string) bool {
	one, errOne := os.Lstat(a)
	two, errTwo := os.Lstat(b)
	return errOne == nil && errTwo == nil && os.SameFile(one, two)
}

// held tells why a file would not let itself be deleted, or nil.
func held(path string) error {
	var info unix.Stat_t
	if err := unix.Lstat(path, &info); err != nil {
		return err
	}
	return unix.Access(filepath.Dir(path), unix.W_OK|unix.X_OK)
}

func statusOfCode(code syscall.Errno) Status {
	switch code {
	case unix.EACCES, unix.EPERM, unix.EROFS:
		return Denied
	case unix.ENOENT, unix.ENOTDIR, unix.ELOOP:
		return Gone
	case unix.ENODEV, unix.ENXIO, unix.ENOMEDIUM:
		return Unplugged
	case unix.EHOSTDOWN, unix.EHOSTUNREACH, unix.ENETDOWN, unix.ENETUNREACH, unix.ECONNREFUSED, unix.ECONNABORTED,
		unix.ECONNRESET, unix.ETIMEDOUT, unix.ENOTCONN, unix.ESTALE:
		return Unreachable
	}
	return Failed
}

// statusOfChangeCode is "" for what a folder that is only read may give too.
func statusOfChangeCode(code syscall.Errno) Status {
	switch code {
	case unix.EEXIST, unix.ENOTEMPTY:
		return Exists
	case unix.EBUSY, unix.ETXTBSY:
		return InUse
	case unix.ENOSPC, unix.EDQUOT, unix.EFBIG:
		return Full
	case unix.ENAMETOOLONG, unix.EINVAL, unix.EILSEQ: // a disk of Windows refuses more
		return BadName
	}
	return ""
}

// erase deletes the links that are in a folder, not what they lead to.
func (linuxSystem) erase(path string) error { return os.RemoveAll(path) }

// recycle moves a file or a folder to the trash, as the specification of
// freedesktop.org says. With lost, there is no trash for it, and it is still there.
func (linuxSystem) recycle(path string) (lost bool, err error) {
	if _, err := os.Lstat(path); err != nil {
		return false, err
	}
	// Where it is, for the trash to be able to put it back.
	folder, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return false, err
	}
	original := filepath.Join(folder, filepath.Base(path))
	trash, stored, err := trashFor(folder, original)
	if err != nil || trash == "" {
		return trash == "" && err == nil, err
	}
	return intoTrash(trash, path, stored, time.Now())
}

// trashFor gives the trash of what is in a folder, "" without one, and the path to
// write in it: whole for the trash of the home folder, else from the top of the disk.
func trashFor(folder, original string) (trash, stored string, err error) {
	data, err := folders.Data()
	if err != nil {
		return "", "", err
	}
	on, err := device(folder)
	if err != nil {
		return "", "", err
	}
	if home, err := device(existing(data)); err == nil && home == on {
		trash = filepath.Join(data, "Trash")
		if err := os.MkdirAll(trash, 0o700); err != nil {
			return "", "", err
		}
		return trash, original, nil
	}
	top := "/"
	for _, m := range mounts() {
		if len(m.path) > len(top) && under(folder, m.path) {
			top = m.path
		}
	}
	trash, err = volumeTrash(top, on)
	if err != nil || trash == "" {
		return "", "", err
	}
	stored, err = filepath.Rel(top, original)
	return trash, stored, err
}

// volumeTrash is $top/.Trash/$uid when an administrator made .Trash, else
// $top/.Trash-$uid. Others may write on such a disk: a link, or the folder of
// someone else, is never used.
func volumeTrash(top string, on uint64) (string, error) {
	uid := strconv.Itoa(os.Getuid())
	var candidates []string
	if info, err := os.Lstat(filepath.Join(top, ".Trash")); err == nil && info.IsDir() && info.Mode()&fs.ModeSticky != 0 {
		candidates = append(candidates, filepath.Join(top, ".Trash", uid))
	}
	for _, trash := range append(candidates, filepath.Join(top, ".Trash-"+uid)) {
		err := os.Mkdir(trash, 0o700)
		// A disk that cannot be written to is not one without a trash.
		if errors.Is(err, unix.EROFS) {
			return "", unix.EROFS
		}
		if (err == nil || errors.Is(err, fs.ErrExist)) && ours(trash, on) {
			return trash, nil
		}
	}
	return "", nil
}

// ours tells whether a path is a folder of the user on a device, and not a link.
func ours(path string, on uint64) bool {
	var info unix.Stat_t
	return unix.Lstat(path, &info) == nil && info.Mode&unix.S_IFMT == unix.S_IFDIR && info.Uid == uint32(os.Getuid()) && info.Dev == on
}

func intoTrash(trash, path, stored string, when time.Time) (lost bool, err error) {
	on, err := device(trash)
	if err != nil {
		return false, err
	}
	files, infos := filepath.Join(trash, "files"), filepath.Join(trash, "info")
	for _, folder := range []string{files, infos} {
		if err := os.Mkdir(folder, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return false, err
		}
		if !ours(folder, on) { // a link there would move the file anywhere
			return true, nil
		}
	}
	text := "[Trash Info]\nPath=" + (&url.URL{Path: stored}).EscapedPath() +
		"\nDeletionDate=" + when.Format("2006-01-02T15:04:05") + "\n"
	name := filepath.Base(path)
	ending := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ending)
	// Room for a number and for ".trashinfo" in the 255 bytes of a name.
	for len(stem)+len(ending) > 230 {
		if len(stem) > 0 {
			stem = stem[:len(stem)-1]
		} else {
			ending = ending[:len(ending)-1]
		}
	}
	stem = strings.ToValidUTF8(stem, "")
	for i := 1; i < 1000; i++ {
		free := stem + ending
		if i > 1 {
			free = stem + " " + strconv.Itoa(i) + ending
		}
		// The description comes first, and takes the name.
		info := filepath.Join(infos, free+".trashinfo")
		file, err := os.OpenFile(info, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		_, err = file.WriteString(text)
		if err = errors.Join(err, file.Close()); err == nil {
			err = place(path, filepath.Join(files, free))
		}
		if err == nil {
			return false, nil
		}
		_ = os.Remove(info)
		switch {
		case errors.Is(err, unix.EEXIST): // left without a description
		case errors.Is(err, unix.EXDEV):
			return true, nil
		default:
			return false, err
		}
	}
	return false, unix.EEXIST
}

func device(path string) (uint64, error) {
	var info unix.Stat_t
	err := unix.Stat(path, &info)
	return info.Dev, err
}

// existing is the nearest folder of a path that is there.
func existing(path string) string {
	for {
		if _, err := os.Stat(path); err == nil || filepath.Dir(path) == path {
			return path
		}
		path = filepath.Dir(path)
	}
}
