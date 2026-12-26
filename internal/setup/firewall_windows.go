package setup

import (
	"errors"
	"path/filepath"
	"strconv"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"

	"tivilauncher/internal/programs"
)

// phoneRule is the name of the firewall rule, by which it is also removed.
const phoneRule = "TiviLauncher phone remote"

// Values of the firewall API of Windows.
const (
	firewallTCP            = 6
	firewallInbound        = 1
	firewallAllow          = 1
	firewallPrivateNetwork = 2
)

// allowPhone lets phones reach the launcher installed in dir, or Windows would
// ask, behind a launcher that fills the screen. Public networks stay closed.
func allowPhone(dir string) error {
	return withFirewall(func(rules *ole.IDispatch) error {
		if err := call(rules, "Remove", phoneRule); err != nil { // no error if missing; two may share a name
			return err
		}
		return withRule(dir, func(rule *ole.IDispatch) error { return call(rules, "Add", rule) })
	})
}

func removePhoneRule() error {
	return withFirewall(func(rules *ole.IDispatch) error { return call(rules, "Remove", phoneRule) })
}

func withFirewall(action func(rules *ole.IDispatch) error) error {
	return withObject("HNetCfg.FwPolicy2", func(policy *ole.IDispatch) error {
		value, err := oleutil.GetProperty(policy, "Rules")
		if err != nil {
			return err
		}
		rules := value.ToIDispatch()
		defer rules.Release()
		return action(rules)
	})
}

func withRule(dir string, action func(rule *ole.IDispatch) error) error {
	return withObject("HNetCfg.FWRule", func(rule *ole.IDispatch) error {
		for _, property := range []struct {
			name  string
			value any
		}{
			{"Name", phoneRule},
			{"Description", "Lets a phone on the home network be the remote of TiviLauncher."},
			{"ApplicationName", filepath.Join(dir, programs.Launcher)},
			{"Protocol", firewallTCP}, // before the port, which depends on it
			{"LocalPorts", strconv.Itoa(programs.PhonePort)},
			{"RemoteAddresses", "LocalSubnet"},
			{"Direction", firewallInbound},
			{"Profiles", firewallPrivateNetwork},
			{"Action", firewallAllow},
			{"Enabled", true},
		} {
			if _, err := oleutil.PutProperty(rule, property.name, property.value); err != nil {
				return errors.Join(errors.New(property.name), err)
			}
		}
		return action(rule)
	})
}

func call(object *ole.IDispatch, method string, argument any) error {
	_, err := oleutil.CallMethod(object, method, argument)
	return err
}
