package extras

import (
	"context"
	"os/exec"
)

// run waits for the installer.
func run(ctx context.Context, path string, args []string) error {
	return exec.CommandContext(ctx, path, args...).Run()
}
