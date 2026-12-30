package firewall

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
)

// Windows checks each value as it is set. The rule is not added.
func TestPhoneRule(t *testing.T) {
	err := withRule(phoneRule(`C:\Program Files\TiviLauncher\tivilauncher.exe`), func(rule *ole.IDispatch) error {
		for name, want := range map[string]string{
			"ApplicationName": `C:\Program Files\TiviLauncher\tivilauncher.exe`,
			"LocalPorts":      "8443",
			"Protocol":        "6",
			"Direction":       "1",
			"Profiles":        "2",
			"Action":          "1",
			"Enabled":         "true",
			"RemoteAddresses": "LocalSubnet",
		} {
			got, err := oleutil.GetProperty(rule, name)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if text := fmt.Sprint(got.Value()); text != want {
				t.Errorf("%s = %s, want %s", name, text, want)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCastRule(t *testing.T) {
	r := castRule(`C:\a\uxplay.exe`)
	if r.name() != castRuleName || r.program() != `C:\a\uxplay.exe` {
		t.Errorf("%s for %s", r.name(), r.program())
	}
	if err := withRule(r, func(*ole.IDispatch) error { return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestAllowNeedsElevation(t *testing.T) {
	if windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("elevated: would really change the firewall")
	}
	if err := Allow(filepath.Join(t.TempDir(), "a.exe")); err == nil {
		t.Error("no error")
	}
}

// Reads the real rules, which needs no administrator.
func TestAllowed(t *testing.T) {
	if allowed, err := Allowed(filepath.Join(t.TempDir(), "a.exe")); err != nil || allowed {
		t.Errorf("unknown program: %v, %v", allowed, err)
	}
}

func TestObstacleTo(t *testing.T) {
	got, err := ObstacleTo(filepath.Join(t.TempDir(), "a.exe"))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%q", got) // depends on the PC: none when its firewall is off
}
