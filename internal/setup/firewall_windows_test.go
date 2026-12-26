package setup

import (
	"fmt"
	"testing"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
)

// Windows checks each value as it is set. The rule is not added.
func TestPhoneRule(t *testing.T) {
	err := withRule(`C:\Program Files\TiviLauncher`, func(rule *ole.IDispatch) error {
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

func TestFirewallNeedsElevation(t *testing.T) {
	if windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("elevated: would really change the firewall")
	}
	if err := allowPhone(t.TempDir()); err == nil {
		t.Error("no error")
	}
}
