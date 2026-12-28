// Package power puts the PC to sleep, restarts it or shuts it down.
package power

import (
	"context"
	"fmt"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	logind  = "org.freedesktop.login1"
	manager = logind + ".Manager"
	path    = dbus.ObjectPath("/org/freedesktop/login1")

	// asleep, the clock of the timer stops: this is time awake.
	wakeTimeout = 2 * time.Minute
)

// Sleep returns once the PC has woken up.
func Sleep() error {
	return onSystemBus(func(conn *dbus.Conn) error { return suspend(conn, wakeTimeout) })
}

// Restart returns as soon as logind accepts to restart.
func Restart() error {
	return onSystemBus(func(conn *dbus.Conn) error { return ask(conn, "Reboot") })
}

// ShutDown returns as soon as logind accepts to shut down.
func ShutDown() error {
	return onSystemBus(func(conn *dbus.Conn) error { return ask(conn, "PowerOff") })
}

func onSystemBus(do func(*dbus.Conn) error) error {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return fmt.Errorf("system bus: %w", err)
	}
	defer func() { _ = conn.Close() }()
	return do(conn)
}

// ask never lets logind ask for a password, which the remote could not type.
func ask(conn *dbus.Conn, method string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := conn.Object(logind, path).CallWithContext(ctx, manager+"."+method, 0, false).Err; err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	return nil
}

// suspend waits for the signal that logind sends on the way back.
func suspend(conn *dbus.Conn, timeout time.Duration) error {
	signals := make(chan *dbus.Signal, 8)
	conn.Signal(signals)
	defer conn.RemoveSignal(signals)
	if err := conn.AddMatchSignal(dbus.WithMatchObjectPath(path), dbus.WithMatchInterface(manager),
		dbus.WithMatchMember("PrepareForSleep")); err != nil {
		return fmt.Errorf("watch the sleep: %w", err)
	}
	if err := ask(conn, "Suspend"); err != nil {
		return err
	}
	late := time.NewTimer(timeout)
	defer late.Stop()
	for {
		select {
		case s, ok := <-signals:
			if !ok {
				return fmt.Errorf("Suspend: the system bus closed")
			}
			if s.Name == manager+".PrepareForSleep" && len(s.Body) == 1 && s.Body[0] == false {
				return nil
			}
		case <-late.C:
			return fmt.Errorf("Suspend: logind did not say that the PC woke up")
		}
	}
}
