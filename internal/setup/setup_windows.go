package setup

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/config"
	"tivilauncher/internal/cookies"
	"tivilauncher/internal/etw"
	"tivilauncher/internal/firewall"
	"tivilauncher/internal/programs"
	"tivilauncher/internal/remotefilter"
	"tivilauncher/internal/shell"
	"tivilauncher/internal/update"
)

const (
	// TaskName identifies the scheduled task.
	TaskName = "TiviLauncherBridge"
	// ConfigName and LogDir live next to the installed programs: only
	// administrators can write there, and the bridge runs elevated.
	ConfigName = "bridge.json"
	LogDir     = "logs"

	oldTaskName = "TvShellBridge" // before the program was renamed

	replacedSuffix = ".replaced"
	replaceTimeout = 5 * time.Second
)

// Options describes an installation.
type Options struct {
	SourceDir string            // holds the programs, unless Files does
	Files     map[string][]byte // the programs, by name
	Version   string            // of the programs, for Windows to show
	// EnableTracing turns the Bluetooth trace on instead of refusing without it.
	EnableTracing bool
	RemoteFilter  []byte      // checked archive of the driver to install, if any
	StopTracing   bool        // once the driver has proved to work, turn the trace off
	Desktop       bool        // adds a shortcut on the desktop; without it, one that is there stays
	User          string      // name or SID of the account the task runs for, empty for the current one
	SessionName   string      // ETW session to clean up on removal
	Started       func() bool // whether a bridge process exists in this session
	Ready         func() bool // whether it is connected and working
	Out           io.Writer
}

// Reasons for a failure that a person can act on.
var (
	// ErrRestart is not a failure: the bridge starts with the next session.
	ErrRestart      = errors.New("restart Windows for the remote to work")
	ErrOldVersion   = errors.New("the bridge of TvShell, the former name, is installed: run \"tvshell-bridge uninstall\" first")
	ErrBridge       = errors.New("the bridge is not working")
	ErrByHand       = errors.New("a bridge started by hand is running: close it first")
	ErrOtherAccount = errors.New("another account starts on TiviLauncher")
	ErrRemoteFilter = errors.New("the driver of the remote is not installed, and Bluetooth tracing is off")
)

var exitCodes = []error{ErrRestart, ErrOldVersion, ErrBridge, ErrByHand, ErrOtherAccount, ErrRemoteFilter}

// firstExitCode leaves 1 for the other failures and 2 for a crash of Go.
const firstExitCode = 10

// ExitCode tells the reason to the program that asked, see Reason.
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	for i, reason := range exitCodes {
		if errors.Is(err, reason) {
			return firstExitCode + i
		}
	}
	return 1
}

// Reason is the opposite of ExitCode.
func Reason(exitCode uint32) error {
	if exitCode == 0 {
		return nil
	}
	if i := int(exitCode) - firstExitCode; i >= 0 && i < len(exitCodes) {
		return exitCodes[i]
	}
	return fmt.Errorf("exit code %d", exitCode)
}

// OldVersion reports whether the program is installed under its former name.
func OldVersion() bool {
	old, err := taskExists(oldTaskName)
	return err == nil && old
}

// Install copies the programs, registers the task and starts it. Running it
// again upgrades the programs and keeps the configuration.
func Install(o Options) (err error) {
	if err := requireElevation(); err != nil {
		return err
	}
	if old, err := taskExists(oldTaskName); err != nil {
		return err
	} else if old {
		// Both would send every key.
		return ErrOldVersion
	}
	tracing := etw.CheckBluetoothTracing()
	if _, serves := remotefilter.Serves(); tracing != nil && !o.EnableTracing && o.RemoteFilter == nil && !serves {
		return fmt.Errorf("%w\nInstall the driver xiaomi-remote-filter, or run \"%s tracing on\" and restart Windows, then install again",
			tracing, programs.Bridge)
	}
	dir, err := programs.Dir()
	if err != nil {
		return err
	}
	sid, err := userSID(o.User)
	if err != nil {
		return err
	}
	replaced, err := shell.Accounts()
	if err != nil {
		return err
	}
	if len(replaced) > 0 && !slices.ContainsFunc(replaced, func(a shell.Account) bool { return a.SID == sid }) {
		// There is one task: it would leave the TV without a remote.
		return fmt.Errorf("%w: add \"--user %s\"", ErrOtherAccount, replaced[0].Name)
	}
	files, err := o.programs(dir)
	if err != nil {
		return err
	}
	configPath := filepath.Join(dir, ConfigName)
	if _, err := config.Load(configPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("fix or delete the existing configuration: %w", err)
	}

	if err := os.MkdirAll(filepath.Join(dir, LogDir), 0o755); err != nil {
		return err
	}
	upgrade, err := taskExists(TaskName)
	if err != nil {
		return err
	}
	if upgrade {
		defer func() {
			if err != nil && !errors.Is(err, ErrRestart) {
				// Better the previous version than a dead remote.
				_ = schtasks(nil, "/Run", "/TN", TaskName)
			}
		}()
	}
	if err := stopTask(o, upgrade); err != nil {
		return err
	}
	removeReplaced(dir)
	// Of an interrupted update, which the bridge would otherwise undo.
	if err := os.RemoveAll(filepath.Join(dir, backupName)); err != nil {
		return err
	}
	for name, data := range files {
		if err := retry(func() error { return replaceFile(filepath.Join(dir, name), data) }); err != nil {
			return fmt.Errorf("%w (is TiviLauncher still running?)", err)
		}
	}
	if _, err := os.Stat(configPath); errors.Is(err, fs.ErrNotExist) {
		if err := os.WriteFile(configPath, config.DefaultJSON(), 0o644); err != nil {
			return err
		}
	}
	if err := errors.Join(register(o.Out, dir, sid), addToWindows(dir, o.Version)); err != nil {
		return err
	}
	if err := firewall.Allow(filepath.Join(dir, programs.Launcher)); err != nil {
		// Windows will ask instead.
		fmt.Fprintf(o.Out, "The firewall was not opened for phones: %v\n", err)
	}
	if err := cookies.Put(dir); err != nil {
		// The browser then shows the banners.
		fmt.Fprintf(o.Out, "The extension for the cookies was not installed: %v\n", err)
	}
	if o.Desktop {
		if err := addDesktopShortcut(dir); err != nil {
			return fmt.Errorf("shortcut on the desktop: %w", err)
		}
	}
	if o.RemoteFilter != nil {
		// The trace is there for a driver that does not install.
		if err := remotefilter.Install(o.RemoteFilter, dir, o.Out); err != nil {
			fmt.Fprintf(o.Out, "The driver of the remote was not installed: %v\n", err)
		}
	}
	_, serves := remotefilter.Serves()
	switch readingOf(serves, tracing == nil, o.EnableTracing, remotefilter.Installed() != "") {
	case enableTrace:
		// Last: from now on Windows records more, and only for an installed bridge.
		// Turned on here, it goes away with the first button read through the driver.
		if err := errors.Join(etw.SetBluetoothTracing(true), etw.AllowStopTracing()); err != nil {
			return err
		}
	case awaitRestart:
		return ErrRestart
	case unreadable:
		return ErrRemoteFilter
	}
	if o.StopTracing && tracing == nil {
		if err := etw.AllowStopTracing(); err != nil {
			return err
		}
	}
	if !serves && etw.RestartNeeded() {
		return ErrRestart
	}
	if me, err := userSID(""); err != nil {
		return err
	} else if me != sid {
		// A task can only run in a session of its own account.
		_ = schtasks(nil, "/Run", "/TN", TaskName) // works if that account is logged on
		fmt.Fprintf(o.Out, "Installed in %s. The bridge starts when %s logs on.\n"+
			"If %s is logged on already, log it off and on to use the new version.\n", dir, o.User, o.User)
	} else {
		if err := startTask(o, dir); err != nil {
			return err
		}
		fmt.Fprintf(o.Out, "Installed in %s and running. The bridge starts at each logon.\n", dir)
	}
	if etw.CheckBluetoothTracing() != nil {
		return nil
	}
	fmt.Fprintf(o.Out, "\nSECURITY: Bluetooth tracing is on. Any program allowed to trace can read all\n"+
		"Bluetooth traffic, including what is typed on a Bluetooth keyboard and pairing\n"+
		"keys. To undo: \"%s uninstall\", then \"%s tracing off\".\n", programs.Bridge, programs.Bridge)
	return nil
}

// reading is what is left to do for the remote to be read.
type reading int

const (
	readable     reading = iota
	enableTrace          // the user accepted it, and the driver does not serve
	awaitRestart         // the driver is there, but Windows still uses its own
	unreadable
)

func readingOf(serves, tracing, mayTrace, packaged bool) reading {
	switch {
	case serves || tracing:
		return readable
	case mayTrace:
		return enableTrace
	case packaged:
		return awaitRestart
	}
	return unreadable
}

func (o Options) programs(dir string) (map[string][]byte, error) {
	if o.Files != nil {
		for _, name := range programs.All {
			if len(o.Files[name]) == 0 {
				return nil, fmt.Errorf("%s is missing", name)
			}
		}
		return o.Files, nil
	}
	if same, err := sameDir(o.SourceDir, dir); err != nil || same {
		return nil, errors.Join(err, errors.New("install from the build directory, not from the installed copy"))
	}
	files := make(map[string][]byte)
	for _, name := range programs.All {
		data, err := os.ReadFile(filepath.Join(o.SourceDir, name))
		if err != nil {
			return nil, err
		}
		files[name] = data
	}
	return files, nil
}

// Stop pauses the installed bridge until Start or the next logon.
func Stop(o Options) error {
	if err := requireInstalled(); err != nil {
		return err
	}
	if err := stopTask(o, true); err != nil {
		return err
	}
	fmt.Fprintln(o.Out, "Stopped until the next logon.")
	return nil
}

// Start resumes the installed bridge.
func Start(o Options) error {
	if err := requireInstalled(); err != nil {
		return err
	}
	dir, err := programs.Dir()
	if err != nil {
		return err
	}
	if err := startTask(o, dir); err != nil {
		return err
	}
	fmt.Fprintln(o.Out, "Running.")
	return nil
}

func requireInstalled() error {
	if err := requireElevation(); err != nil {
		return err
	}
	exists, err := taskExists(TaskName)
	if err == nil && !exists {
		err = errors.New("the bridge is not installed")
	}
	return err
}

// stopTask waits for the process to be gone, then ends the trace it leaves
// behind: nobody would read it, yet it would keep recording Bluetooth traffic.
func stopTask(o Options, exists bool) error {
	if exists {
		_ = schtasks(nil, "/End", "/TN", TaskName) // fails when it is not running
	}
	if err := retry(func() error {
		if o.Started() {
			return ErrByHand
		}
		return nil
	}); err != nil {
		return err
	}
	return etw.StopByName(o.SessionName)
}

func startTask(o Options, dir string) error {
	if err := schtasks(o.Out, "/Run", "/TN", TaskName); err != nil {
		return err
	}
	return retry(func() error {
		if !o.Ready() {
			return fmt.Errorf("%w, see %s", ErrBridge, filepath.Join(dir, LogDir))
		}
		return nil
	})
}

// Uninstall removes everything but a configuration the user has edited.
// It succeeds when there is nothing to remove.
func Uninstall(o Options) error {
	if err := requireElevation(); err != nil {
		return err
	}
	dir, err := programs.Dir()
	if err != nil {
		return err
	}
	if replaced, err := shell.Accounts(); err != nil {
		return err
	} else if len(replaced) > 0 {
		var lines []string
		for _, a := range replaced {
			lines = append(lines, fmt.Sprintf("%s (%s)", a.Name, a.File))
		}
		return fmt.Errorf("%w; run \"%s uninstall\" there first,\n"+
			"or delete the file if the account is gone:\n  %s", ErrOtherAccount, programs.Shell, strings.Join(lines, "\n  "))
	}
	exists, err := taskExists(TaskName)
	if err != nil {
		return err
	}
	if err := stopTask(o, exists); err != nil {
		return err
	}
	// Early, for a failure to leave a way to try again: it also removes a
	// certificate that the whole PC trusts.
	if err := remotefilter.Uninstall(dir, o.Out); err != nil {
		return err
	}
	if exists {
		if err := schtasks(o.Out, "/Delete", "/TN", TaskName, "/F"); err != nil {
			return err
		}
	}
	if exists, err := taskExists(update.TaskName); err != nil {
		return err
	} else if exists {
		if err := schtasks(o.Out, "/Delete", "/TN", update.TaskName, "/F"); err != nil {
			return err
		}
	}
	if err := errors.Join(ignoreMissing(update.RemoveResult(dir)), os.RemoveAll(filepath.Join(dir, backupName))); err != nil {
		return err
	}
	if err := StopLauncher(dir); err != nil {
		return err
	}
	onRestart := false
	for _, name := range programs.All {
		later, err := removeProgram(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		onRestart = onRestart || later
	}
	if err := cookies.Remove(dir); err != nil {
		return err
	}
	if err := firewall.Remove(); err != nil {
		// Harmless: it only opens the port to a program that is gone.
		fmt.Fprintf(o.Out, "The firewall rule %q was not removed: %v\n", firewall.RuleName, err)
	}
	// Late, for a failure to leave a way to try again.
	if err := removeFromWindows(); err != nil {
		return err
	}
	removeReplaced(dir)
	if err := os.RemoveAll(filepath.Join(dir, LogDir)); err != nil {
		return err
	}
	configPath := filepath.Join(dir, ConfigName)
	data, err := os.ReadFile(configPath)
	switch {
	case err == nil && !bytes.Equal(data, config.DefaultJSON()):
		fmt.Fprintf(o.Out, "Kept your edited configuration: %s\n", configPath)
	case err == nil:
		if err := os.Remove(configPath); err != nil {
			return err
		}
		fallthrough
	default:
		// Not RemoveAll: anything else in there is not ours.
		if err := ignoreMissing(os.Remove(dir)); err != nil && onRestart {
			return removeOnRestart(dir)
		} else if err != nil {
			fmt.Fprintf(o.Out, "Left in place: %v\n", err)
		}
	}
	fmt.Fprintln(o.Out, "Uninstalled.")
	if etw.CheckBluetoothTracing() == nil {
		fmt.Fprintf(o.Out, "Bluetooth tracing is a separate setting, still on: \"%s tracing off\".\n", programs.Bridge)
	}
	return nil
}

// Status describes the installation. It does not need elevation.
func Status(o Options) error {
	dir, err := programs.Dir()
	if err != nil {
		return err
	}
	_, statErr := os.Stat(filepath.Join(dir, programs.BridgeWindowless))
	exists, err := taskExists(TaskName)
	if err != nil {
		return err
	}
	tracing := "on"
	if err := etw.CheckBluetoothTracing(); err != nil {
		tracing = "off (" + err.Error() + ")"
	}
	driver := "not serving the remote"
	if version, serves := remotefilter.Serves(); serves {
		driver = version
	}
	fmt.Fprintf(o.Out, "installed  %s\nscheduled  %s\nrunning    %s\ndriver     %s\ntracing    %s\n",
		yesNo(statErr == nil), yesNo(exists), yesNo(o.Ready()), driver, tracing)
	return nil
}

func register(out io.Writer, dir, sid string) error {
	return errors.Join(
		create(out, dir, TaskName, taskSpec{
			Description: "Turns the Xiaomi remote into keyboard keys for TiviLauncher.",
			Logon:       true,
			UserSID:     sid,
			RunLevel:    "HighestAvailable",
			Command:     filepath.Join(dir, programs.BridgeWindowless),
			Arguments:   `--log-dir "` + filepath.Join(dir, LogDir) + `"`,
		}),
		create(out, dir, update.TaskName, taskSpec{
			Description: "Installs signed updates of TiviLauncher.",
			UserSID:     sid,
			RunLevel:    "HighestAvailable",
			Command:     filepath.Join(dir, programs.Updater),
		}))
}

func create(out io.Writer, dir, name string, task taskSpec) error {
	document, err := task.render()
	if err != nil {
		return err
	}
	// Not in the temporary directory, where another program could swap it.
	path := filepath.Join(dir, "task.xml")
	if err := os.WriteFile(path, document, 0o600); err != nil {
		return err
	}
	return errors.Join(schtasks(out, "/Create", "/TN", name, "/XML", path, "/F"), os.Remove(path))
}

var procGetConsoleWindow = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleWindow")

// schtasks hides the output when out is nil, for calls allowed to fail.
func schtasks(out io.Writer, args ...string) error {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(system, "schtasks.exe"), args...)
	if attached, _, _ := procGetConsoleWindow.Call(); attached == 0 {
		const createNoWindow = 0x08000000 // or one would flash on the TV
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	}
	if out != nil {
		// Straight to the console, whose code page schtasks uses, or to a log.
		cmd.Stderr = out
		if out == os.Stdout {
			cmd.Stderr = os.Stderr
		}
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("schtasks %s: %w", args[0], err)
	}
	return nil
}

// taskExists looks at the task's file, because schtasks reports a missing task
// and a denied access the same way.
func taskExists(name string) (bool, error) {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return false, err
	}
	_, err = os.Stat(filepath.Join(system, "Tasks", name))
	switch {
	case err == nil, errors.Is(err, fs.ErrPermission):
		return true, nil
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	}
	return false, err
}

func requireElevation() error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errors.New("this command must run as administrator")
	}
	return nil
}

// CurrentUser returns the SID of the current account, for Options.User.
func CurrentUser() (string, error) { return userSID("") }

func userSID(name string) (string, error) {
	if isSID(name) {
		sid, err := windows.StringToSid(name)
		if err != nil {
			return "", fmt.Errorf("account %q: %w", name, err)
		}
		if _, _, kind, err := sid.LookupAccount(""); err != nil || kind != windows.SidTypeUser {
			return "", errors.Join(err, fmt.Errorf("%q is not a user account", name))
		}
		return sid.String(), nil
	}
	if name == "" {
		user, err := windows.GetCurrentProcessToken().GetTokenUser()
		if err != nil {
			return "", err
		}
		return user.User.Sid.String(), nil
	}
	sid, _, kind, err := windows.LookupSID("", name)
	if err != nil {
		return "", fmt.Errorf("account %q: %w", name, err)
	}
	if kind != windows.SidTypeUser {
		return "", fmt.Errorf("%q is not a user account", name)
	}
	return sid.String(), nil
}

// writeSynced makes sure that a power cut cannot leave an empty program behind.
func writeSynced(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	return errors.Join(err, file.Sync(), file.Close())
}

func replaceFile(path string, data []byte) error {
	next := path + ".new"
	if err := writeSynced(next, data); err != nil {
		return err
	}
	if os.Rename(next, path) == nil {
		return nil
	}
	// Windows does not replace a running program, but lets it be renamed.
	aside := fmt.Sprintf("%s.%d%s", path, time.Now().UnixNano(), replacedSuffix)
	if err := os.Rename(path, aside); err != nil {
		return errors.Join(err, os.Remove(next))
	}
	if err := os.Rename(next, path); err != nil {
		return errors.Join(err, os.Rename(aside, path), os.Remove(next))
	}
	return nil
}

// removeReplaced deletes what replaceFile put aside, unless it still runs.
func removeReplaced(dir string) {
	files, _ := filepath.Glob(filepath.Join(dir, "*"+replacedSuffix))
	for _, file := range files {
		_ = os.Remove(file)
	}
}

// retry waits out the moment a terminated process still holds its file.
func retry(action func() error) error {
	deadline := time.Now().Add(replaceTimeout)
	for {
		err := action()
		if err == nil || time.Now().After(deadline) {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func sameDir(a, b string) (bool, error) {
	absolute, err := filepath.Abs(a)
	return strings.EqualFold(filepath.Clean(absolute), filepath.Clean(b)), err
}

func ignoreMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
