// Package netstate tells whether the computer is online.
package netstate

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// NMConnectivityState.
const (
	connectivityUnknown = 0
	connectivityNone    = 1
	connectivityPortal  = 2
	connectivityFull    = 4
)

var routes = "/proc/net/route"

// Online reports what NetworkManager and the kernel know, without sending
// anything. It says yes when they do not know, since a wrong alert is worse than
// none.
func Online() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	level, err := connectivity(ctx)
	if err != nil {
		level = connectivityNone // no NetworkManager: the routes tell
	}
	return online(level, hasRoute())
}

// online trusts the routes when NetworkManager sees nothing: it may not be the
// one that runs the network, as with systemd-networkd.
func online(level uint32, route bool) bool {
	switch level {
	case connectivityUnknown, connectivityPortal, connectivityFull:
		return true
	case connectivityNone:
		return route
	}
	return false
}

// hasRoute tells whether there is a default route, and says yes when the table
// cannot be read.
func hasRoute() bool {
	data, err := os.ReadFile(routes)
	if err != nil {
		return true
	}
	for line := range strings.Lines(string(data)) {
		f := strings.Fields(line)
		if len(f) >= 8 && f[1] == "00000000" && f[7] == "00000000" {
			return true
		}
	}
	return false
}

func connectivity(ctx context.Context) (uint32, error) {
	conn, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
	if err != nil {
		return 0, err
	}
	defer func() { _ = conn.Close() }()
	return ask(ctx, conn)
}

func ask(ctx context.Context, conn *dbus.Conn) (uint32, error) {
	const manager = "org.freedesktop.NetworkManager"
	var value dbus.Variant
	err := conn.Object(manager, "/org/freedesktop/NetworkManager").
		CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", dbus.FlagNoAutoStart, manager, "Connectivity").Store(&value)
	if err != nil {
		return 0, err
	}
	var level uint32
	err = value.Store(&level)
	return level, err
}
