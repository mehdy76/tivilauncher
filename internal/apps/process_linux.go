package apps

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// info is what the kernel tells about a process.
type info struct {
	pid, parent int
	started     uint64 // since the PC started: with pid, it names a process for good
	dead        bool   // ended, but its parent has not asked how
}

func processInfo(pid int) (info, error) {
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return info{}, err
	}
	// The name, in brackets, may hold spaces and brackets.
	fields := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))
	if len(fields) < 20 {
		return info{}, errors.New("unexpected /proc/PID/stat")
	}
	parent, err := strconv.Atoi(fields[1])
	if err != nil {
		return info{}, err
	}
	started, err := strconv.ParseUint(fields[19], 10, 64)
	return info{pid: pid, parent: parent, started: started, dead: fields[0] == "Z" || fields[0] == "X"}, err
}

// imagePath returns the file of the program that a process runs.
func imagePath(pid int) string {
	path, err := os.Readlink("/proc/" + strconv.Itoa(pid) + "/exe")
	if err != nil {
		return "" // of another user
	}
	return strings.TrimSuffix(path, " (deleted)") // it was updated since
}

// arguments returns the command line of a process.
func arguments(pid int) []string {
	line, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimRight(string(line), "\x00"), "\x00")
}

func processes() (list []info) {
	names, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	for _, name := range names {
		if pid, err := strconv.Atoi(name.Name()); err == nil {
			if p, err := processInfo(pid); err == nil {
				list = append(list, p)
			}
		}
	}
	return list
}

// ancestry returns a process and those it descends from, up to this program or to the
// first process, which are left out.
func ancestry(pid int) (list []info) {
	for pid > 1 && pid != os.Getpid() && len(list) < 64 {
		p, err := processInfo(pid)
		if err != nil {
			break
		}
		list = append(list, p)
		pid = p.parent
	}
	return list
}

// descendants returns what a process started, directly or not, among list. This program
// and what it started are never part of it, unless it is asked for itself.
func descendants(pid int, list []info) (found []info) {
	children := make(map[int][]info)
	for _, p := range list {
		children[p.parent] = append(children[p.parent], p)
	}
	level := []int{pid}
	for len(level) > 0 {
		var next []int
		for _, parent := range level {
			for _, p := range children[parent] {
				if p.pid != os.Getpid() {
					found, next = append(found, p), append(next, p.pid)
				}
			}
		}
		level = next
	}
	return found
}

// killRounds is more than enough for a program that starts others while it is ended.
const killRounds = 100

// killUnder ends all that a process started, and the process itself if asked.
func killUnder(root info, itself bool) {
	for range killRounds {
		list := descendants(root.pid, processes())
		if now, err := processInfo(root.pid); itself && err == nil && now.started == root.started {
			list = append(list, now)
		}
		list = slices.DeleteFunc(list, func(p info) bool { return p.dead })
		if len(list) == 0 {
			return
		}
		for _, p := range list {
			_ = unix.Kill(p.pid, unix.SIGKILL)
		}
		pause()
	}
}

// runs reports whether a process is the program at path. A script runs as its
// interpreter, which gets its path.
func runs(pid int, path string) bool {
	if path == "" {
		return false
	}
	args := arguments(pid)
	if slices.Contains(args[:min(len(args), 2)], path) {
		return true
	}
	image := imagePath(pid)
	if image == "" {
		return false
	}
	if image == path {
		return true
	}
	real, err := filepath.EvalSymlinks(path)
	return err == nil && image == real
}
