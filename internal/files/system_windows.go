package files

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procWNetGetConnection = windows.NewLazySystemDLL("mpr.dll").NewProc("WNetGetConnectionW")

type windowsSystem struct{}

func newSystem() system { return windowsSystem{} }

// Attributes of a file that keep it from the phones, and from being changed.
const (
	attrHidden = windows.FILE_ATTRIBUTE_HIDDEN
	attrSystem = windows.FILE_ATTRIBUTE_SYSTEM
)

var driveTypes = map[uint32]string{
	windows.DRIVE_REMOVABLE: "removable",
	windows.DRIVE_FIXED:     "fixed",
	windows.DRIVE_REMOTE:    "network",
	windows.DRIVE_CDROM:     "optical",
	windows.DRIVE_RAMDISK:   "memory",
}

// drives only asks Windows, never the disks.
func (windowsSystem) drives() []Drive {
	drives := []Drive{}
	letters, err := windows.GetLogicalDrives()
	if err != nil {
		return drives
	}
	for i := range 26 {
		if letters&(1<<i) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		name, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		if kind := driveTypes[windows.GetDriveType(name)]; kind != "" {
			drives = append(drives, Drive{root, kind})
		}
	}
	return drives
}

// places are where Windows keeps them for this user, which may be OneDrive or another
// disk. Whether they exist is not looked at: that could wait for a server.
func (windowsSystem) places() []Place {
	places := []Place{}
	for _, known := range []struct {
		id     string
		folder *windows.KNOWNFOLDERID
	}{
		{"videos", windows.FOLDERID_Videos},
		{"pictures", windows.FOLDERID_Pictures},
		{"music", windows.FOLDERID_Music},
		{"downloads", windows.FOLDERID_Downloads},
		{"documents", windows.FOLDERID_Documents},
		{"desktop", windows.FOLDERID_Desktop},
	} {
		if path, err := windows.KnownFolderPath(known.folder, windows.KF_FLAG_DONT_VERIFY); err == nil && path != "" {
			places = append(places, Place{known.id, filepath.Clean(path)})
		}
	}
	return places
}

func (windowsSystem) volume(root string) (Volume, error) {
	var v Volume
	path, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return v, err
	}
	// Known even when the server is off: the page can still name the drive.
	v.Label = shareOf(root[:2])
	var label [windows.MAX_PATH + 1]uint16
	if err := windows.GetVolumeInformation(path, &label[0], uint32(len(label)), nil, nil, nil, nil, 0); err != nil {
		return v, err
	}
	if v.Label == "" {
		v.Label = windows.UTF16ToString(label[:])
	}
	return v, windows.GetDiskFreeSpaceEx(path, &v.Free, &v.Total, nil)
}

// shareOf is the name of the share behind a letter, or "".
func shareOf(letter string) string {
	local, err := windows.UTF16PtrFromString(letter)
	if err != nil {
		return ""
	}
	var remote [1024]uint16
	size := uint32(len(remote))
	if code, _, _ := procWNetGetConnection.Call(uintptr(unsafe.Pointer(local)), uintptr(unsafe.Pointer(&remote[0])), uintptr(unsafe.Pointer(&size))); code != 0 {
		return ""
	}
	path := windows.UTF16ToString(remote[:])
	return path[strings.LastIndexByte(path, '\\')+1:]
}

func statusOfCode(code syscall.Errno) Status {
	switch code {
	case windows.ERROR_ACCESS_DENIED, windows.ERROR_LOGON_FAILURE, windows.ERROR_INVALID_PASSWORD,
		windows.ERROR_NETWORK_ACCESS_DENIED, windows.ERROR_CANT_ACCESS_FILE, windows.ERROR_PRIVILEGE_NOT_HELD,
		0x80310000: // locked by BitLocker
		return Denied
	case windows.ERROR_FILE_NOT_FOUND, windows.ERROR_PATH_NOT_FOUND, windows.ERROR_DIRECTORY, windows.ERROR_INVALID_NAME, windows.ERROR_CANT_RESOLVE_FILENAME:
		return Gone
	case windows.ERROR_NOT_READY, windows.ERROR_NO_MEDIA_IN_DRIVE, windows.ERROR_DEVICE_NOT_CONNECTED, windows.ERROR_WRONG_DISK,
		windows.ERROR_NO_SUCH_DEVICE, windows.ERROR_INVALID_DRIVE, windows.ERROR_DEV_NOT_EXIST, windows.ERROR_MEDIA_CHANGED,
		windows.ERROR_DEVICE_REMOVED:
		return Unplugged
	case windows.ERROR_BAD_NETPATH, windows.ERROR_BAD_NET_NAME, windows.ERROR_NETNAME_DELETED, windows.ERROR_UNEXP_NET_ERR,
		windows.ERROR_NETWORK_UNREACHABLE, windows.ERROR_HOST_UNREACHABLE, windows.ERROR_CONNECTION_REFUSED, windows.ERROR_CONNECTION_ABORTED,
		windows.ERROR_NO_NETWORK, windows.ERROR_NO_NET_OR_BAD_PATH, windows.ERROR_NOT_CONNECTED, windows.ERROR_SEM_TIMEOUT,
		windows.ERROR_REM_NOT_LIST, windows.ERROR_CONNECTION_UNAVAIL:
		return Unreachable
	}
	return Failed
}

// private are folders of Windows and of the programs, with all that is in them:
// passwords, sessions, and what starts by itself.
func (windowsSystem) private() []string {
	return knownPaths(windows.FOLDERID_Windows, windows.FOLDERID_ProgramFiles, windows.FOLDERID_ProgramFilesX86, windows.FOLDERID_ProgramData,
		windows.FOLDERID_RoamingAppData, windows.FOLDERID_LocalAppData, windows.FOLDERID_LocalAppDataLow)
}

// anchors are folders that must stay where they are, but not what is in them.
func (windowsSystem) anchors() []string {
	return knownPaths(windows.FOLDERID_Profile, windows.FOLDERID_Public, windows.FOLDERID_SkyDrive)
}

func knownPaths(folders ...*windows.KNOWNFOLDERID) []string {
	var paths []string
	for _, folder := range folders {
		if path, err := windows.KnownFolderPath(folder, windows.KF_FLAG_DONT_VERIFY); err == nil && path != "" {
			paths = append(paths, filepath.Clean(path))
		}
	}
	return paths
}

// attributes also hides what starts with a dot, where programs keep keys and sessions.
func (windowsSystem) attributes(path string) (uint32, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	attributes, err := windows.GetFileAttributes(name)
	if strings.HasPrefix(filepath.Base(path), ".") {
		attributes |= windows.FILE_ATTRIBUTE_HIDDEN
	}
	return attributes, err
}

// finalPath is where a file or a folder really is, whatever links and short names led
// to it.
func finalPath(path string) (string, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	handle, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(handle)
	return pathOf(handle)
}

func pathOf(handle windows.Handle) (string, error) {
	buffer := make([]uint16, 1<<15)
	n, err := windows.GetFinalPathNameByHandle(handle, &buffer[0], uint32(len(buffer)), 0)
	if err != nil {
		return "", err
	}
	path := windows.UTF16ToString(buffer[:min(int(n), len(buffer))])
	if share, ok := strings.CutPrefix(path, `\\?\UNC\`); ok {
		return `\\` + share, nil
	}
	return strings.TrimPrefix(path, `\\?\`), nil
}

// place gives a file its name, unless something already has it.
func place(from, to string) error {
	old, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(old, name, 0)
}

// held tells why Windows would not let a file be deleted, or nil.
func held(path string) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	handle, err := windows.CreateFile(name, windows.DELETE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return err
	}
	return windows.CloseHandle(handle)
}

// under tells whether a path is a folder, or in it.
func under(path, folder string) bool {
	folder = strings.TrimSuffix(folder, `\`)
	return len(path) >= len(folder) && strings.EqualFold(path[:len(folder)], folder) && (len(path) == len(folder) || path[len(folder)] == '\\')
}

// samePath compares two paths as Windows does.
func samePath(a, b string) bool { return strings.EqualFold(a, b) }

// validName is stricter than Windows, which would drop a last dot, and refuses the two
// files that tell it how to show a folder and a disk.
func validName(name string) bool {
	return name != "" && name == strings.TrimSpace(name) && !strings.HasSuffix(name, ".") && filepath.IsLocal(name) &&
		len(utf16.Encode([]rune(name))) <= 255 && !strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || strings.ContainsRune(`\/:*?"<>|`, r) }) &&
		!strings.EqualFold(name, "desktop.ini") && !strings.EqualFold(name, "autorun.inf")
}

// statusOfChangeCode is "" for what a folder that is only read may give too.
func statusOfChangeCode(code syscall.Errno) Status {
	switch code {
	case windows.ERROR_ALREADY_EXISTS, windows.ERROR_FILE_EXISTS:
		return Exists
	case windows.ERROR_SHARING_VIOLATION, windows.ERROR_LOCK_VIOLATION, windows.ERROR_USER_MAPPED_FILE:
		return InUse
	case windows.ERROR_DISK_FULL, windows.ERROR_HANDLE_DISK_FULL, windows.ERROR_FILE_TOO_LARGE:
		return Full
	}
	return ""
}

// volumeOf refuses devices, streams, ways up, and whatever is not a whole path written
// the usual way.
func volumeOf(path string) (string, error) {
	if path != filepath.Clean(path) || !filepath.IsAbs(path) || strings.ContainsAny(path, "\x00/?*\"<>|") {
		return "", errPath
	}
	volume := filepath.VolumeName(path)
	rest := strings.TrimPrefix(path[len(volume):], `\`)
	if strings.HasPrefix(volume, `\\.`) || strings.Contains(rest, ":") || rest != "" && !filepath.IsLocal(rest) {
		return "", errPath
	}
	return strings.ToUpper(volume), nil
}

// validate accepts the drives and what is under them, and usual folders that Windows
// was told to keep on a share. Any other share is refused, as Windows signs in to
// whatever server a path names.
func (s *service) validate(path string) (volume string, err error) {
	if volume, err = volumeOf(path); err != nil {
		return "", err
	}
	if len(volume) == 2 && volume[1] == ':' {
		return volume, nil
	}
	for _, place := range s.system.places() {
		if strings.EqualFold(path, place.Path) || len(path) > len(place.Path) && path[len(place.Path)] == '\\' && strings.EqualFold(path[:len(place.Path)], place.Path) {
			return volume, nil
		}
	}
	return "", errPath
}

func (s *service) plugged(volume string) bool {
	return !strings.HasSuffix(volume, ":") || slices.ContainsFunc(s.system.drives(), func(d Drive) bool {
		return strings.EqualFold(d.Path, volume+`\`)
	})
}

// isRoot tells whether a path that was validated is a drive itself.
func isRoot(root, _ string) bool { return len(root) == 3 }

// confined lets a link lead anywhere that is not private: every disk has its letter.
func (*service) confined(string) bool { return true }

func entryOf(_ string, info fs.FileInfo) Entry {
	entry := Entry{Name: info.Name(), Size: info.Size()}
	if at := info.ModTime(); at.Year() > 1980 { // some disks do not know
		entry.Modified = at.UnixMilli()
	}
	folder := info.IsDir()
	if data, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		entry.Hidden = data.FileAttributes&(syscall.FILE_ATTRIBUTE_HIDDEN|syscall.FILE_ATTRIBUTE_SYSTEM) != 0
		// Also a junction or a link to a folder.
		folder = folder || data.FileAttributes&syscall.FILE_ATTRIBUTE_DIRECTORY != 0
	}
	if folder {
		entry.Kind, entry.Size = Folder, 0
	} else {
		entry.Kind = kindOf(entry.Name)
	}
	return entry
}

// pin gives the path to work in a folder by, and where it really is. Windows keeps a
// folder by its path.
func pin(folder string) (at, real string, done func(), err error) {
	return folder, folder, func() {}, nil
}

func openFile(path string) (*os.File, error) { return os.Open(path) }

// openedPath is where an open file really is.
func openedPath(file *os.File) (string, error) { return pathOf(windows.Handle(file.Fd())) }

// freeSpace is what the user may still write in a folder.
func freeSpace(folder string) (free uint64, err error) {
	root, err := windows.UTF16PtrFromString(folder)
	if err != nil {
		return 0, err
	}
	return free, windows.GetDiskFreeSpaceEx(root, &free, nil, nil)
}
