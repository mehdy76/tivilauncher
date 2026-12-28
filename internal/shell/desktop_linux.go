package shell

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// DesktopName is what our session calls itself, in packaging/linux/tivilauncher.desktop.
const DesktopName = "TiviLauncher"

// SessionEnded waits while the system shuts down, and returns true if that was
// cancelled. It returns false at once otherwise. The end of the session alone comes as
// a signal, which ends this program.
func SessionEnded() bool {
	bus, err := dbus.ConnectSystemBus()
	if err != nil {
		return false
	}
	defer bus.Close()
	if !shuttingDown(bus) {
		return false
	}
	for shuttingDown(bus) {
		time.Sleep(time.Second)
	}
	return true
}

func shuttingDown(bus *dbus.Conn) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var ending bool
	err := bus.Object("org.freedesktop.login1", "/org/freedesktop/login1").
		CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, "org.freedesktop.login1.Manager", "PreparingForShutdown").
		Store(&ending)
	return err == nil && ending
}

// HasDesktop tells whether this session has another desktop, which then starts its own
// programs and handles the volume keys.
func HasDesktop() bool { return isDesktop(os.Getenv("XDG_CURRENT_DESKTOP")) }

func isDesktop(names string) bool {
	return names != "" && !strings.EqualFold(names, DesktopName)
}

// StartDesktop has nothing to start: once the session ends, the login screen offers the
// desktops that are installed.
func StartDesktop() error { return nil }
