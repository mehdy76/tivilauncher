package update

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"tivilauncher/internal/programs"
)

// The package may first have to wait for the system to finish its own updates.
const installTimeout = 6 * time.Minute

// native is what this system downloads.
var native = Linux

// StateDir belongs to root: the result of the last installation, and in WorkDir,
// which only root reads, the packages.
const (
	StateDir = "/var/lib/tivilauncher"
	WorkDir  = StateDir + "/update"
)

// resultFile is not in the folder of the programs, which only the package changes.
func resultFile(dir string) string {
	if installed, err := programs.Dir(); err == nil && filepath.Clean(dir) == installed {
		dir = StateDir
	}
	return filepath.Join(dir, resultName)
}

// share lets the account of the TV read what root wrote.
func share(path string) error { return os.Chmod(path, 0o644) }

// Install starts the program that installs, and waits for the programs to be in place.
// dir is where they are.
func Install(ctx context.Context, dir, version string) error {
	ctx, cancel := context.WithTimeout(ctx, installTimeout)
	defer cancel()
	started := modified(dir)
	// It outlives the launcher, which has to make room for the new one.
	command := exec.Command(filepath.Join(dir, programs.Updater))
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := command.Start(); err != nil {
		return fmt.Errorf("start the installation: %w", err)
	}
	ended := make(chan error, 1)
	go func() { ended <- command.Wait() }()
	return awaitResult(ctx, dir, started, version, ended)
}

// Send gives root the release that is in dir. It goes through a pipe: root opens no
// file that the user could swap.
func Send(w io.Writer, dir string) error {
	description, err := readFile(filepath.Join(dir, Linux.Manifest), maxManifest)
	if err != nil {
		return err
	}
	archive, err := readFile(filepath.Join(dir, Linux.Archive), maxArchive)
	if err != nil {
		return err
	}
	for _, data := range [][]byte{description, archive} {
		if err := binary.Write(w, binary.BigEndian, uint32(len(data))); err != nil {
			return err
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
	}
	return nil
}

// Receive returns the package that Send gives, checked in memory: only its signature
// makes it trusted.
func Receive(r io.Reader) (version string, archive []byte, err error) {
	return receive(r, publicKey(), Version)
}

func receive(r io.Reader, key []byte, current string) (string, []byte, error) {
	description, err := readBlock(r, maxManifest)
	if err != nil {
		return "", nil, err
	}
	m, err := Linux.parse(description, key)
	if err != nil {
		return "", nil, err
	}
	if !Newer(m.Version, current) {
		return m.Version, nil, fmt.Errorf("%s is not newer than %s", m.Version, current)
	}
	archive, err := readBlock(r, maxArchive)
	if err != nil {
		return m.Version, nil, err
	}
	if !m.matches(archive) {
		return m.Version, nil, errors.New("the package is not the one that was signed")
	}
	return m.Version, archive, Linux.check(archive)
}

func readBlock(r io.Reader, limit uint32) ([]byte, error) {
	var size uint32
	if err := binary.Read(r, binary.BigEndian, &size); err != nil {
		return nil, err
	}
	if size > limit {
		return nil, errors.New("larger than expected")
	}
	data := make([]byte, size)
	_, err := io.ReadFull(r, data)
	return data, err
}
