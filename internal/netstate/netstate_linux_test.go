package netstate

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestOnline(t *testing.T) {
	for _, c := range []struct {
		level       uint32
		route, want bool
	}{{0, false, true}, {1, false, false}, {1, true, true}, {2, true, true}, {3, true, false}, {4, false, true}} {
		if online(c.level, c.route) != c.want {
			t.Errorf("%+v", c)
		}
	}
	t.Logf("this computer: %v", Online())
}

func TestHasRoute(t *testing.T) {
	defer func(real string) { routes = real }(routes)
	routes = filepath.Join(t.TempDir(), "route")
	if !hasRoute() {
		t.Error("an unreadable table is not an alert")
	}
	const head = "Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\n"
	local := "eth0\t0001A8C0\t00000000\t0001\t0\t0\t0\t00FFFFFF\n"
	for content, want := range map[string]bool{head + local: false, head + "eth0\t00000000\t0101A8C0\t0003\t0\t0\t100\t00000000\n": true} {
		if err := os.WriteFile(routes, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if hasRoute() != want {
			t.Errorf("%q: %v", content, !want)
		}
	}
}

type properties struct{}

func (properties) Get(_, _ string) (dbus.Variant, *dbus.Error) {
	return dbus.MakeVariant(uint32(connectivityPortal)), nil
}

func TestAsksNetworkManager(t *testing.T) {
	cmd := exec.Command("dbus-daemon", "--session", "--nofork", "--print-address")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Skip("no dbus-daemon:", err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	address, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	conn, err := dbus.Connect(strings.TrimSpace(address))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := ask(t.Context(), conn); err == nil {
		t.Error("no NetworkManager, and no error")
	}
	if err := conn.Export(properties{}, "/org/freedesktop/NetworkManager", "org.freedesktop.DBus.Properties"); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.RequestName("org.freedesktop.NetworkManager", 0); err != nil {
		t.Fatal(err)
	}
	if level, err := ask(t.Context(), conn); level != connectivityPortal || err != nil {
		t.Errorf("%d, %v", level, err)
	}
}
