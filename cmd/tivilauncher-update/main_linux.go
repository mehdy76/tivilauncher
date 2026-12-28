// Command tivilauncher-update installs the release that the launcher has downloaded.
// The launcher runs it as the user: it runs itself again as root, through polkit, and
// gives it the release. The part that is root takes no path and no option, has no
// network access of its own and trusts nothing but the signature.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"tivilauncher/internal/bridgestate"
	"tivilauncher/internal/folders"
	"tivilauncher/internal/logfile"
	"tivilauncher/internal/programs"
	"tivilauncher/internal/setup"
	"tivilauncher/internal/update"
)

const (
	logName    = "update.log"
	logBytes   = 1 << 18
	logBackups = 1
	// startTimeout covers closing the previous launcher and starting the new one.
	startTimeout = time.Minute
	// answerTimeout is longer: it only serves when nobody answers.
	answerTimeout = 2 * time.Minute
	checkTimeout  = 10 * time.Second
)

// What root is asked for: polkit only allows the first one, see
// packaging/linux/org.tivilauncher.policy, and systemd runs the second one.
const (
	installCommand = "install"
	recoverCommand = "recover"
)

// What both parts say to each other.
const (
	inPlace = "in place" // from root: the new version can start
	works   = "works"    // from the user: its home screen shows
	fails   = "fails"
)

var pkexec = "/usr/bin/pkexec"

func main() {
	if err := dispatch(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "tivilauncher-update:", err)
		os.Exit(1)
	}
}

func dispatch(args []string) error {
	switch {
	case len(args) == 0:
		return ask()
	case len(args) > 1:
		return errors.New("expected one command at most")
	}
	switch args[0] {
	case update.CheckCommand:
		return nil // it starts, which is all that is asked
	case installCommand, recoverCommand:
		return asRoot(args[0])
	}
	return errors.New("unknown command")
}

// ask gives the release to root, and tells it whether the new version works.
func ask() error {
	if os.Geteuid() == 0 {
		return errors.New("run this command as the account of the TV")
	}
	dir, err := programs.Dir()
	if err != nil {
		return err
	}
	local, err := folders.Data()
	if err != nil {
		return err
	}
	data := filepath.Join(local, "TiviLauncher")
	file, err := logfile.Open(filepath.Join(data, "logs", logName), logBytes, logBackups)
	if err != nil {
		return err
	}
	defer file.Close()
	log := slog.New(slog.NewJSONHandler(file, nil))
	// The supervisor waits for this before it starts a launcher that stopped.
	release, err := bridgestate.Hold(update.Installing)
	if err != nil {
		log.Error("not started", "error", err)
		return err
	}
	defer release()

	cmd := exec.Command(pkexec, "--disable-internal-agent", filepath.Join(dir, programs.Updater), installCommand)
	var said strings.Builder
	cmd.Stderr = &said
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		log.Error("not started", "error", err)
		return err
	}
	// It fails when root stops reading, and root then says why.
	sent := update.Send(in, update.Dir(data))
	if sent != nil {
		_ = in.Close()
	}
	for lines := bufio.NewScanner(out); lines.Scan(); {
		version, ok := strings.CutPrefix(lines.Text(), inPlace+" ")
		if !ok {
			continue
		}
		answer := works
		if !homeShows(version) {
			answer = fails
			log.Error("the new home screen did not start", "version", version)
			// The supervisor starts the previous version once it is back.
			if err := stopLauncher(dir); err != nil {
				log.Error("the launcher still runs", "error", err)
			}
		}
		_, _ = fmt.Fprintln(in, answer)
	}
	if err := cmd.Wait(); err != nil {
		err = errors.Join(err, sent, errors.New(strings.TrimSpace(said.String())))
		log.Error("not installed", "error", err)
		return err
	}
	log.Info("installed")
	return nil
}

func homeShows(version string) bool {
	for deadline := time.Now().Add(startTimeout); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if bridgestate.Held(update.Usable(version)) {
			return true
		}
	}
	return false
}

// stopLauncher ends the launchers of this account that were installed in dir. One being
// developed is elsewhere.
func stopLauncher(dir string) error {
	links, err := filepath.Glob("/proc/[0-9]*/exe")
	if err != nil {
		return err
	}
	var errs []error
	for _, link := range links {
		path, err := os.Readlink(link) // refused for the other accounts
		if err != nil || strings.TrimSuffix(path, " (deleted)") != filepath.Join(dir, programs.Launcher) {
			continue
		}
		if pid, err := strconv.Atoi(filepath.Base(filepath.Dir(link))); err == nil {
			errs = append(errs, syscall.Kill(pid, syscall.SIGKILL))
		}
	}
	return errors.Join(errs...)
}

func asRoot(command string) error {
	if os.Geteuid() != 0 {
		return errors.New("this command must run as root")
	}
	unix.Umask(0o022)
	// The session of who asked may end: not this in the middle of a package.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGHUP, syscall.SIGINT, syscall.SIGPIPE)
	file, err := logfile.Open(filepath.Join(setup.LogDir, logName), logBytes, logBackups)
	if err != nil {
		return err
	}
	defer file.Close()
	log := slog.New(slog.NewJSONHandler(file, nil))
	if command == recoverCommand {
		if !setup.Interrupted(update.WorkDir) {
			return nil
		}
		err := setup.Recover(update.WorkDir)
		log.Info("the last update was interrupted, going back", "error", err)
		return err
	}

	in := bufio.NewReader(os.Stdin)
	version, archive, err := update.Receive(in)
	if err == nil {
		log.Info("installing", "version", version, "from", update.Version)
		err = setup.Update(update.WorkDir, version, archive, func() error { return confirm(in, version) })
	}
	result := update.Result{Version: version}
	if err != nil {
		result.Error = err.Error()
		log.Error("previous version kept", "version", version, "error", err)
	} else {
		log.Info("installed", "version", version)
	}
	return errors.Join(err, result.Write(update.StateDir))
}

// confirm tells the launcher that the programs are in place, and waits for the home
// screen of the new one.
func confirm(in *bufio.Reader, version string) error {
	dir, err := programs.Dir()
	if err != nil {
		return err
	}
	// Nothing else would notice before the next login, or the next update.
	for _, name := range []string{programs.Shell, programs.Updater} {
		ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
		err := exec.CommandContext(ctx, filepath.Join(dir, name), update.CheckCommand).Run()
		cancel()
		if err != nil {
			return fmt.Errorf("%s does not start: %w", name, err)
		}
	}
	if err := (update.Result{Version: version}).Write(update.StateDir); err != nil {
		return err
	}
	fmt.Println(inPlace, version)
	answer := make(chan string, 1)
	go func() {
		line, _ := in.ReadSlice('\n') // nothing when the user logs out
		answer <- strings.TrimSpace(string(line))
	}()
	select {
	case said := <-answer:
		if said == works {
			return nil
		}
	case <-time.After(answerTimeout):
	}
	return errors.New("the new home screen did not start")
}
