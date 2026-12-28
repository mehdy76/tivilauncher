// Package media pauses whatever is playing on the PC, through the MPRIS players
// that applications register on the session bus.
package media

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/godbus/dbus/v5"
)

const (
	busPrefix  = "org.mpris.MediaPlayer2."
	playerPath = dbus.ObjectPath("/org/mpris/MediaPlayer2")
	playerFace = "org.mpris.MediaPlayer2.Player"

	playing = "Playing"
	paused  = "Paused"

	// proxy repeats another player, which would then be told twice.
	proxy = "playerctld"
	// chromium is the name that any Electron application may register.
	chromium = "chromium"

	ancestors = 10 // enough for a web view in a sandbox
)

var procRoot = "/proc"

// order is something to ask to the players that have a given status.
type order struct {
	verb   string // for messages
	method string
	can    string // property that says the player takes it
	states []string
}

var (
	pause    = order{"pause", "Pause", "CanPause", []string{playing}}
	resume   = order{"resume", "Play", "CanPlay", []string{paused}}
	next     = order{"skip", "Next", "CanGoNext", []string{playing, paused}}
	previous = order{"go back", "Previous", "CanGoPrevious", []string{playing, paused}}
)

// PausePlaying pauses every player that is currently playing and returns how many
// accepted. It never starts playback. A player that fails or refuses is reported
// in the error, and the others are still paused.
//
// An application that never answers holds the call until ctx ends, so give ctx a
// deadline. When ctx ends first the count is 0, although pauses already requested
// may still take effect.
func PausePlaying(ctx context.Context) (int, error) {
	return request(ctx, pause, "")
}

// Pause does the same for the program exe only. It returns 0 without an error
// when the program plays nothing.
func Pause(ctx context.Context, exe string) (int, error) {
	if exe == "" {
		return 0, nil // an unknown program, not every program
	}
	return request(ctx, pause, exe)
}

// Resume starts again what the program exe has paused.
func Resume(ctx context.Context, exe string) (int, error) {
	if exe == "" {
		return 0, nil
	}
	return request(ctx, resume, exe)
}

// Skip goes to the next thing that the program exe plays, or to the previous one.
// It returns 0 when the program plays nothing or has nothing else to play.
func Skip(ctx context.Context, exe string, forward bool) (int, error) {
	if exe == "" {
		return 0, nil
	}
	what := previous
	if forward {
		what = next
	}
	return request(ctx, what, exe)
}

// Playing returns how many players are playing.
func Playing(ctx context.Context) (int, error) {
	conn, names, err := players(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = conn.Close() }()
	count := 0
	for _, s := range statuses(ctx, conn, names) {
		if s == playing {
			count++
		}
	}
	return count, ctx.Err()
}

// players connects to the session bus and lists the names of the players.
func players(ctx context.Context) (*dbus.Conn, []string, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	conn, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
	if err != nil {
		return nil, nil, fmt.Errorf("session bus: %w", err)
	}
	var all []string
	if err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.ListNames", 0).Store(&all); err != nil {
		_ = conn.Close()
		return nil, nil, fmt.Errorf("list the players: %w", err)
	}
	var names []string
	for _, name := range all {
		if short, ok := strings.CutPrefix(name, busPrefix); ok && short != proxy {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return conn, names, nil
}

// statuses asks every player at once, so a slow one delays nobody. One that does
// not answer, or has just left, has no status.
func statuses(ctx context.Context, conn *dbus.Conn, names []string) []string {
	calls := make([]*dbus.Call, len(names))
	done := make(chan *dbus.Call, len(names))
	for i, name := range names {
		calls[i] = conn.Object(name, playerPath).GoWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, done, playerFace, "PlaybackStatus")
	}
	for range names {
		select {
		case <-done:
		case <-ctx.Done():
			return nil
		}
	}
	out := make([]string, len(names))
	for i, call := range calls {
		var value dbus.Variant
		if call.Store(&value) == nil {
			out[i], _ = value.Value().(string)
		}
	}
	return out
}

// request gives an order to the players of the program exe, or to all without one.
func request(ctx context.Context, what order, exe string) (int, error) {
	conn, names, err := players(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = conn.Close() }()
	if exe != "" {
		names = ofProgram(ctx, conn, names, exe)
	}
	var wanted []string
	for i, status := range statuses(ctx, conn, names) {
		if slices.Contains(what.states, status) {
			wanted = append(wanted, names[i])
		}
	}

	results := make(chan error, len(wanted))
	for _, name := range wanted {
		go func() { results <- tell(ctx, conn.Object(name, playerPath), name, what) }()
	}
	count := 0
	var errs []error
	for range wanted {
		if err := <-results; err != nil {
			errs = append(errs, err)
		} else {
			count++
		}
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return count, errors.Join(errs...)
}

func tell(ctx context.Context, player dbus.BusObject, name string, what order) error {
	name = strings.TrimPrefix(name, busPrefix)
	// A player that cannot, ignores the call without saying so.
	var can dbus.Variant
	err := player.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, playerFace, what.can).Store(&can)
	if able, ok := can.Value().(bool); err == nil && ok && !able {
		return fmt.Errorf("%s %s: the application refused", what.verb, name)
	}
	if err := player.CallWithContext(ctx, playerFace+"."+what.method, 0).Err; err != nil {
		return fmt.Errorf("%s %s: %w", what.verb, name, err)
	}
	return nil
}

// ofProgram keeps the players of one program. The owner of a name is often a part
// of it, such as the browser process of an Electron application, so the parents
// of the owner are looked at too. Only when no process tells, as behind the proxy
// of a sandbox, is the name of the player trusted.
func ofProgram(ctx context.Context, conn *dbus.Conn, names []string, exe string) []string {
	target := exe
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		target = resolved
	}
	var found []string
	for _, name := range names {
		var pid uint32
		err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetConnectionUnixProcessID", 0, name).Store(&pid)
		if err == nil && runs(int(pid), exe, target) {
			found = append(found, name)
		}
	}
	if len(found) > 0 {
		return found
	}
	for _, name := range names {
		short := strings.TrimPrefix(name, busPrefix)
		if !strings.HasPrefix(short, chromium) && matches(short, exe) {
			found = append(found, name)
		}
	}
	return found
}

// runs tells whether a process, or one that started it, is the program.
func runs(pid int, exe, target string) bool {
	for range ancestors {
		if pid <= 1 {
			break
		}
		dir := filepath.Join(procRoot, strconv.Itoa(pid))
		if link, err := os.Readlink(filepath.Join(dir, "exe")); err == nil {
			link = strings.TrimSuffix(link, " (deleted)") // updated meanwhile
			if link == target || link == exe {
				return true
			}
		}
		// A launcher script leaves its name as the first argument, or as the
		// one of the shell that reads it.
		line, _ := os.ReadFile(filepath.Join(dir, "cmdline"))
		args := strings.SplitN(string(line), "\x00", 3)
		for _, arg := range args[:min(2, len(args))] {
			if arg != "" && (arg == exe || arg == target) {
				return true
			}
		}
		pid = parent(dir)
	}
	return false
}

func parent(dir string) int {
	data, err := os.ReadFile(filepath.Join(dir, "stat"))
	if err != nil {
		return 0
	}
	// The name, between brackets, may hold anything.
	_, rest, _ := strings.Cut(string(data[max(0, strings.LastIndexByte(string(data), ')')):]), " ")
	fields := strings.Fields(rest)
	if len(fields) < 2 {
		return 0
	}
	id, _ := strconv.Atoi(fields[1])
	return id
}
