package cast

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/job"
)

// run starts the program without a console. It ends with this one.
func run(ctx context.Context, p Program, output func(io.Reader)) error {
	group, err := job.New()
	if err != nil {
		return err
	}
	defer group.Close()
	command := exec.CommandContext(ctx, p.Exe, p.Args...)
	command.Dir, command.Env = filepath.Dir(p.Exe), p.Env
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	reader, err := command.StdoutPipe()
	if err != nil {
		return err
	}
	if err := command.Start(); err != nil {
		return fmt.Errorf("start the receiver: %w", err)
	}
	if err := group.Add(command.Process); err != nil {
		_ = command.Process.Kill()
		return errors.Join(err, command.Wait())
	}
	output(reader) // until it ends
	return command.Wait()
}
