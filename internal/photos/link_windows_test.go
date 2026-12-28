package photos

import (
	"fmt"
	"os/exec"
)

// linkFolder makes a junction, which needs no rights.
func linkFolder(link, to string) error {
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, to).CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w", out, err)
	}
	return nil
}
