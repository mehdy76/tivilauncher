package power

import (
	"errors"
	"fmt"

	"github.com/jezek/xgb/dpms"

	"tivilauncher/internal/x11"
)

// ScreenOff turns the screens off until the next press. The programs go on.
func ScreenOff() error {
	c, err := x11.Shared()
	if err != nil {
		return err
	}
	if err := c.Need(x11.DPMS); err != nil {
		return err
	}
	able, err := dpms.Capable(c.Conn).Reply()
	if err != nil {
		return fmt.Errorf("DPMSCapable: %w", err)
	}
	if !able.Capable {
		return errors.New("the X server cannot turn this screen off")
	}
	// The delays first: enabled as it is, the server would also turn the screen off by
	// itself, in the middle of a film.
	if err := dpms.SetTimeoutsChecked(c.Conn, 0, 0, 0).Check(); err != nil {
		return fmt.Errorf("DPMSSetTimeouts: %w", err)
	}
	if err := dpms.EnableChecked(c.Conn).Check(); err != nil {
		return fmt.Errorf("DPMSEnable: %w", err)
	}
	if err := dpms.ForceLevelChecked(c.Conn, dpms.DPMSModeOff).Check(); err != nil {
		return fmt.Errorf("DPMSForceLevel: %w", err)
	}
	return nil
}
