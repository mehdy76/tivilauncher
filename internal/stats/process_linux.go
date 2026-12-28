package stats

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

const kernelThread = 0x00200000 // PF_KTHREAD

// readProcess reads /proc/PID/stat: the name between brackets may hold anything,
// and the other fields follow it.
func (m machine) readProcess(pid uint32) (p process, ok bool) {
	dir := filepath.Join(m.proc, strconv.FormatUint(uint64(pid), 10))
	line := text(dir, "stat")
	open, end := strings.IndexByte(line, '('), strings.LastIndexByte(line, ')')
	if open < 0 || end < open {
		return p, false
	}
	f := strings.Fields(line[end+1:]) // from the state, the third field
	if len(f) < 20 {
		return p, false
	}
	count := func(field int) int64 {
		n, _ := strconv.ParseInt(f[field-3], 10, 64)
		return n
	}
	// A dead one waits for its parent, and takes nothing.
	if f[0] == "Z" || f[0] == "X" || count(9)&kernelThread != 0 {
		return p, false
	}
	p = process{
		id: pid, parent: uint32(count(4)), session: uint32(count(6)), name: line[open+1 : end],
		created: count(22), busy: (count(14) + count(15)) * (10_000_000 / ticks), threads: int(count(20)),
	}
	// The name of stat is cut at 15 characters: the one of the file is whole.
	if path := m.path(pid); path != "" {
		p.name = base(path)
	} else if first, _, _ := strings.Cut(text(dir, "cmdline"), "\x00"); strings.HasPrefix(base(first), p.name) {
		p.name = base(first)
	}
	return p, true
}

// path is the file of a process, "" when it may not be told.
func (m machine) path(pid uint32) string {
	link, err := os.Readlink(filepath.Join(m.proc, strconv.FormatUint(uint64(pid), 10), "exe"))
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(link, " (deleted)") // updated meanwhile
}

func (m machine) listProcesses() []process {
	var list []process
	for _, name := range entries(m.proc) {
		pid, err := strconv.ParseUint(name, 10, 32)
		if err != nil {
			continue
		}
		if p, ok := m.readProcess(uint32(pid)); ok {
			list = append(list, p)
		}
	}
	return list
}

// memoryOf is what a process holds and shares with no other, in bytes.
func (m machine) memoryOf(pid uint32) uint64 {
	f := strings.Fields(text(m.proc, strconv.FormatUint(uint64(pid), 10), "statm"))
	if len(f) < 3 {
		return 0
	}
	resident, _ := strconv.ParseUint(f[1], 10, 64)
	shared, _ := strconv.ParseUint(f[2], 10, 64)
	return (resident - min(shared, resident)) * uint64(os.Getpagesize())
}

// handles counts the open files, of the processes of the user only.
func (m machine) handles(pid uint32) int {
	return len(entries(m.proc, strconv.FormatUint(uint64(pid), 10), "fd"))
}

func (m machine) owner(pid uint32) (int, bool) {
	f := strings.Fields(values(text(m.proc, strconv.FormatUint(uint64(pid), 10), "status"))["Uid"])
	if len(f) < 2 {
		return 0, false
	}
	uid, err := strconv.Atoi(f[1]) // the effective one
	return uid, err == nil
}

// plumbing are the programs that the session needs: without one the TV is left
// without picture, sound or network.
var plumbing = []string{
	"Xorg", "Xwayland", "xinit", "startx", "gdm3", "gdm-x-session", "sddm", "lightdm",
	"systemd", "dbus-daemon", "dbus-broker", "dbus-broker-launch",
	"pipewire", "pipewire-pulse", "wireplumber", "pulseaudio",
	"NetworkManager", "wpa_supplicant", "bluetoothd", "polkitd",
}

var systemFolders = []string{"/usr/lib/systemd/", "/usr/libexec/", "/usr/lib/xorg/", "/usr/lib/polkit-1/"}

// judge says who we are, to tell which programs are ours to end.
type judge struct {
	machine
	// above are those that started TiviLauncher: ending one ends the session.
	above map[uint32]bool
}

func (m machine) newJudge(list []process) judge {
	parents := make(map[uint32]uint32, len(list))
	for _, p := range list {
		parents[p.id] = p.parent
	}
	j := judge{machine: m, above: map[uint32]bool{}}
	for at := parents[uint32(m.self)]; at > 0 && !j.above[at]; at = parents[at] {
		j.above[at] = true
	}
	return j
}

// seen is what is read once about a process: its file, and whether it may be ended.
type seen struct{ path, refused string }

// look says why a process may not be ended, or "" if it may. Anything that cannot
// be checked is refused.
func (j judge) look(p process) seen {
	path := j.path(p.id)
	uid, known := j.owner(p.id)
	switch {
	case p.id <= 1 || j.above[p.id]:
		return seen{path, RefusedSystem}
	case !known:
		return seen{path, RefusedElevated}
	case uid == 0:
		return seen{path, RefusedSystem}
	case uid != j.uid:
		return seen{path, RefusedUser}
	case path == "":
		return seen{refused: RefusedElevated} // protected: it kept rights, or hides
	case slices.Contains(plumbing, base(path)) ||
		slices.ContainsFunc(systemFolders, func(dir string) bool { return strings.HasPrefix(path, dir) }):
		return seen{path, RefusedSystem}
	}
	return seen{path, ""}
}

// applicationNames maps the programs to the names of their menu entries.
func (m machine) applicationNames() map[string]string {
	names := map[string]string{}
	for _, dir := range m.applications {
		for _, file := range entries(dir) {
			if !strings.HasSuffix(file, ".desktop") {
				continue
			}
			var name, command string
			var hidden, inEntry bool
			for line := range strings.Lines(text(dir, file)) {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "[") {
					inEntry = line == "[Desktop Entry]"
					continue
				}
				key, value, _ := strings.Cut(line, "=")
				switch {
				case !inEntry:
				case key == "Name":
					name = value
				case key == "Exec":
					first, _, _ := strings.Cut(value, " ")
					command = base(strings.Trim(first, `"`))
				case key == "NoDisplay" && value == "true":
					hidden = true
				}
			}
			// A runner of others says nothing of what it runs.
			if name != "" && command != "" && !hidden && !slices.Contains([]string{"env", "sh", "bash", "flatpak", "snap", "python3"}, command) {
				names[command] = name
			}
		}
	}
	return names
}

// End stops the processes of one program, if every one of them may be. Each is
// checked once held, with the time it started: the kernel may have given its
// number to another since the list was shown.
func End(processes []ProcessID) string { return thisMachine().end(processes) }

func (m machine) end(processes []ProcessID) string {
	list := m.listProcesses()
	own := ownProcesses(list, uint32(m.self))
	j := m.newJudge(list)
	var held []int // pidfds
	defer func() {
		for _, fd := range held {
			_ = unix.Close(fd)
		}
	}()
	for _, p := range processes {
		if own[p.ID] || p.ID <= 1 {
			return Refused
		}
		fd, err := unix.PidfdOpen(int(p.ID), 0)
		if errors.Is(err, unix.ESRCH) || errors.Is(err, unix.EINVAL) {
			continue // gone, or a thread now
		}
		if err != nil {
			return Refused
		}
		now, ok := m.readProcess(p.ID)
		if !ok || strconv.FormatInt(now.created, 10) != p.Created {
			_ = unix.Close(fd)
			continue // another process
		}
		held = append(held, fd)
		if j.look(now).refused != "" {
			return Refused
		}
	}
	if len(held) == 0 {
		return Gone
	}
	result := Ended
	for _, fd := range held {
		// One that stopped by itself meanwhile is not a failure.
		if err := unix.PidfdSendSignal(fd, unix.SIGKILL, nil, 0); err != nil && !errors.Is(err, unix.ESRCH) {
			result = Failed
		}
	}
	return result
}
