package setup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"tivilauncher/internal/update"
)

const (
	packageName  = "tivilauncher"
	architecture = "amd64"

	nextName = "next.deb"
	// previousName exists from the moment the package is being replaced until the new
	// one has proved to work.
	previousName = "previous.deb"
	versionName  = "version" // the one being installed

	packageTimeout = 5 * time.Minute
	queryTimeout   = 30 * time.Second
	lockSeconds    = "120" // another program may be installing something
)

// LogDir holds the log of the updates. The account of the TV can read it.
const LogDir = "/var/log/tivilauncher"

// Update installs the package of a version, which the caller has checked, then calls
// works, which returns an error if the new programs do not work. The previous version
// comes back after any failure, and after an interruption thanks to Recover. Only root
// may write in dir, and in the folders above.
func Update(dir, version string, archive []byte, works func() error) error {
	release, err := lock(dir)
	if err != nil {
		return err
	}
	defer release()
	if Interrupted(dir) {
		if err := recoverPrevious(dir); err != nil {
			return fmt.Errorf("undo the last update, which was interrupted: %w", err)
		}
	}
	next := filepath.Join(dir, nextName)
	if err := writeSynced(next, archive); err != nil {
		return err
	}
	defer os.Remove(next)
	if err := checkPackage(next, version); err != nil {
		return err
	}
	if err := errors.Join(repack(dir), writeSynced(filepath.Join(dir, versionName), []byte(version))); err != nil {
		return fmt.Errorf("keep the previous version: %w", err)
	}
	// Whole only once it has this name.
	if err := errors.Join(os.Rename(filepath.Join(dir, previousName+".new"), filepath.Join(dir, previousName)), syncDir(dir)); err != nil {
		return err
	}
	// apt, unlike dpkg, gets the packages that a new version may need. It removes none.
	if _, err = run(packageTimeout, "apt-get", "-q", "-y", "--no-install-recommends", "--no-remove",
		"-o", "DPkg::Lock::Timeout="+lockSeconds, "install", next); err == nil {
		err = works()
	}
	if err == nil {
		return errors.Join(os.Remove(filepath.Join(dir, previousName)), syncDir(dir))
	}
	if undo := putBack(dir); undo != nil {
		return fmt.Errorf("%w; going back also failed: %w", err, undo) // Recover will try again
	}
	return err
}

// Interrupted reports whether an update was neither confirmed nor undone.
func Interrupted(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, previousName))
	return err == nil
}

// Recover undoes an update that the end of the system interrupted.
func Recover(dir string) error {
	release, err := lock(dir)
	if err != nil {
		return err
	}
	defer release()
	if !Interrupted(dir) {
		return nil
	}
	return recoverPrevious(dir)
}

func recoverPrevious(dir string) error {
	version, err := os.ReadFile(filepath.Join(dir, versionName))
	if err != nil {
		return err
	}
	// Whatever else was being installed. The next command tells if it matters.
	_, _ = run(packageTimeout, "dpkg", "--force-confold", "--configure", "-a")
	if err := putBack(dir); err != nil {
		return err
	}
	return (update.Result{Version: string(version), Error: "interrupted"}).Write(update.StateDir)
}

func putBack(dir string) error {
	previous := filepath.Join(dir, previousName)
	if err := retry(func() error {
		_, err := run(packageTimeout, "dpkg", "--force-confold", "--install", previous)
		return err
	}); err != nil {
		return err
	}
	return errors.Join(os.Remove(previous), syncDir(dir))
}

// retry waits for another program that installs something: dpkg does not.
func retry(action func() error) error {
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(2 * time.Second) {
		err := action()
		if err == nil || !strings.Contains(err.Error(), "lock") || time.Now().After(deadline) {
			return err
		}
	}
}

// checkPackage refuses what is signed, but is not the version of TiviLauncher that the
// signature is about, or is not newer than the installed one.
func checkPackage(path, version string) error {
	for field, want := range map[string]string{"Package": packageName, "Version": version, "Architecture": architecture} {
		got, err := run(queryTimeout, "dpkg-deb", "--field", path, field)
		if err != nil {
			return err
		}
		if got = strings.TrimSpace(got); got != want {
			return fmt.Errorf("the package has %s %q instead of %q", field, got, want)
		}
	}
	installed, err := run(queryTimeout, "dpkg-query", "--show", "--showformat", "${Version}", packageName)
	if err != nil {
		return err
	}
	if !update.Newer(version, installed) {
		return fmt.Errorf("%s is not newer than %s, which is installed", version, installed)
	}
	return nil
}

// repack makes a package of the installed version, from its files: the one that it came
// from may be gone.
func repack(dir string) error {
	tree, err := os.MkdirTemp(dir, "tree-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tree)
	if err := os.Chmod(tree, 0o755); err != nil { // it is the root of the package
		return err
	}
	list, err := run(queryTimeout, "dpkg-query", "--listfiles", packageName)
	if err != nil {
		return err
	}
	for path := range strings.Lines(list) {
		path = strings.TrimSpace(path)
		if !filepath.IsAbs(path) || path == "/." {
			continue
		}
		if err := copyInto(tree, path, path); err != nil {
			return err
		}
	}
	status, err := run(queryTimeout, "dpkg-query", "--status", packageName)
	if err != nil {
		return err
	}
	if err := os.Mkdir(filepath.Join(tree, "DEBIAN"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tree, "DEBIAN", "control"), []byte(control(status)), 0o644); err != nil {
		return err
	}
	scripts, err := run(queryTimeout, "dpkg-query", "--control-path", packageName)
	if err != nil {
		return err
	}
	for path := range strings.Lines(scripts) {
		if path = strings.TrimSpace(path); path == "" {
			continue
		}
		// They are called tivilauncher.postinst and so on.
		if err := copyInto(tree, path, "/DEBIAN/"+strings.TrimPrefix(filepath.Ext(path), ".")); err != nil {
			return err
		}
	}
	// Not compressed: it is there for a minute.
	made := filepath.Join(dir, previousName+".new")
	if _, err := run(packageTimeout, "dpkg-deb", "--root-owner-group", "-Znone", "--build", tree, made); err != nil {
		return err
	}
	file, err := os.Open(made)
	if err != nil {
		return err
	}
	return errors.Join(file.Sync(), file.Close())
}

// control turns the status of an installed package into the description of one.
func control(status string) string {
	var out strings.Builder
	keep := true
	for line := range strings.Lines(status) {
		if !strings.HasPrefix(line, " ") { // or it goes on with the field above
			name, _, _ := strings.Cut(line, ":")
			keep = name != "Status" && name != "Conffiles" && name != "Config-Version" && strings.TrimSpace(line) != ""
		}
		if keep {
			out.WriteString(line)
		}
	}
	return out.String()
}

// copyInto copies a file, a link or a folder without its content. One that somebody
// removed is left out.
func copyInto(tree, path, as string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	to := filepath.Join(tree, as)
	switch {
	case info.IsDir():
		if err := os.MkdirAll(to, 0o755); err != nil {
			return err
		}
		return os.Chmod(to, info.Mode().Perm())
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(path)
		if err != nil {
			return err
		}
		return os.Symlink(target, to)
	case !info.Mode().IsRegular():
		return fmt.Errorf("%s is not a file", path)
	}
	from, err := os.Open(path)
	if err != nil {
		return err
	}
	defer from.Close()
	file, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	_, err = io.Copy(file, from)
	return errors.Join(err, file.Close())
}

// run runs a program of the system, with nothing from the environment of who asked. The
// error has the end of what it said.
func run(timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Path = filepath.Join("/usr/bin", name)
	cmd.Err = nil // of the search in PATH
	cmd.Dir = "/"
	cmd.Env = []string{
		"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "HOME=/root", "LC_ALL=C.UTF-8", "DEBIAN_FRONTEND=noninteractive",
		"NEEDRESTART_SUSPEND=1", // it could restart the session of the TV
	}
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil {
		said := strings.TrimSpace(errs.String())
		return "", fmt.Errorf("%s: %w: %s", name, err, said[max(0, len(said)-1000):])
	}
	return out.String(), nil
}

// lock makes the folder, for root alone, and keeps a second installation out.
func lock(dir string) (release func(), err error) {
	if os.Geteuid() != 0 {
		return nil, errors.New("this command must run as root")
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return nil, err
	}
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if owner, ok := info.Sys().(*syscall.Stat_t); !ok || !info.IsDir() || owner.Uid != 0 || info.Mode().Perm()&0o022 != 0 {
		return nil, fmt.Errorf("%s does not belong to root alone", dir)
	}
	file, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return nil, errors.Join(errors.New("another update is being installed"), file.Close())
	}
	return func() { _ = file.Close() }, nil
}

// writeSynced makes sure that a power cut cannot leave an empty file behind.
func writeSynced(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	return errors.Join(err, file.Sync(), file.Close())
}

func syncDir(dir string) error {
	file, err := os.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(file.Sync(), file.Close())
}
