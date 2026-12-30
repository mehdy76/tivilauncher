// Package firewall lets phones reach the launcher, and what receives their screen,
// through the firewall of Windows.
package firewall

import (
	"errors"
	"strconv"
	"strings"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"

	"tivilauncher/internal/automation"
	"tivilauncher/internal/programs"
)

// The names that Windows shows, and by which the rules are removed.
const (
	RuleName     = "TiviLauncher phone remote"
	castRuleName = "TiviLauncher AirPlay"
)

// Values of the firewall API of Windows.
const (
	protocolTCP    = 6
	protocolAny    = 256
	inbound        = 1
	block, allow   = 0, 1
	privateNetwork = 2
	publicNetwork  = 4
)

// Allow lets the phones of the local network reach the launcher, given by its
// path. Public networks stay closed. It needs an administrator.
//
// Refusing the question of Windows once leaves rules that block the program and
// win over this one: they are turned off.
func Allow(launcher string) error { return add(phoneRule(launcher)) }

// AllowCast does the same for the program that receives the screen of an iPhone, which
// chooses its ports itself.
func AllowCast(receiver string) error { return add(castRule(receiver)) }

func add(r rule) error {
	return withRules(func(rules *ole.IDispatch) error {
		if err := call(rules, "Remove", r.name()); err != nil { // no error if missing; two may share a name
			return err
		}
		if err := withRule(r, func(rule *ole.IDispatch) error { return call(rules, "Add", rule) }); err != nil {
			return err
		}
		return each(rules, r.program(), func(rule *ole.IDispatch, action int) error {
			if action != block {
				return nil
			}
			_, err := oleutil.PutProperty(rule, "Enabled", false)
			return err
		})
	})
}

// Allowed reports whether a rule lets a program in, this one or the one that
// Windows adds when the user accepts its question. Anybody may ask.
func Allowed(program string) (bool, error) {
	allowed, blocked := false, false
	err := withRules(func(rules *ole.IDispatch) error {
		return each(rules, program, func(_ *ole.IDispatch, action int) error {
			allowed = allowed || action == allow
			blocked = blocked || action == block
			return nil
		})
	})
	return allowed && !blocked, err
}

// Obstacle is why no device can reach a program.
type Obstacle string

const (
	Clear   Obstacle = ""
	Blocked Obstacle = "blocked" // no rule lets them in
	Public  Obstacle = "public"  // Windows was told that the network is not that of a home
)

// ObstacleTo looks for what stops the devices of the home network. Anybody may ask.
func ObstacleTo(program string) (Obstacle, error) {
	profile, enabled := 0, false
	err := automation.With("HNetCfg.FwPolicy2", func(policy *ole.IDispatch) error {
		value, err := oleutil.GetProperty(policy, "CurrentProfileTypes")
		if err != nil {
			return err
		}
		profile = publicNetwork
		if current := int(value.Val); current&publicNetwork == 0 || current&privateNetwork != 0 {
			profile = privateNetwork
		}
		on, err := oleutil.GetProperty(policy, "FirewallEnabled", profile)
		if err == nil {
			enabled, _ = on.Value().(bool)
		}
		return err
	})
	if err != nil || !enabled {
		return Clear, err
	}
	if profile == publicNetwork {
		return Public, nil
	}
	allowed, err := Allowed(program)
	if err != nil || allowed {
		return Clear, err
	}
	return Blocked, nil
}

// Remove undoes Allow and AllowCast. It succeeds when there is nothing to remove.
func Remove() error {
	return withRules(func(rules *ole.IDispatch) error {
		return errors.Join(call(rules, "Remove", RuleName), call(rules, "Remove", castRuleName))
	})
}

// each goes through the rules in force for what a program receives on private
// networks.
func each(rules *ole.IDispatch, program string, visit func(rule *ole.IDispatch, action int) error) error {
	return oleutil.ForEach(rules, func(item *ole.VARIANT) error {
		rule := item.ToIDispatch()
		if rule == nil {
			return nil
		}
		defer rule.Release()
		// First what excludes most of the hundreds of rules.
		path, err := oleutil.GetProperty(rule, "ApplicationName")
		if err != nil {
			return err
		}
		if text, _ := path.Value().(string); !strings.EqualFold(text, program) {
			return nil
		}
		enabled, err := oleutil.GetProperty(rule, "Enabled")
		if err != nil {
			return err
		}
		if on, _ := enabled.Value().(bool); !on {
			return nil
		}
		numbers := map[string]int{"Direction": 0, "Profiles": 0, "Action": 0}
		for name := range numbers {
			value, err := oleutil.GetProperty(rule, name)
			if err != nil {
				return err
			}
			numbers[name] = int(value.Val)
		}
		if numbers["Direction"] != inbound || numbers["Profiles"]&privateNetwork == 0 {
			return nil
		}
		return visit(rule, numbers["Action"])
	})
}

func withRules(action func(rules *ole.IDispatch) error) error {
	return automation.With("HNetCfg.FwPolicy2", func(policy *ole.IDispatch) error {
		value, err := oleutil.GetProperty(policy, "Rules")
		if err != nil {
			return err
		}
		rules := value.ToIDispatch()
		defer rules.Release()
		return action(rules)
	})
}

// rule holds the properties of one, in the order in which Windows takes them.
type rule []property

type property struct {
	name  string
	value any
}

func (r rule) name() string    { return r[0].value.(string) }
func (r rule) program() string { return r[2].value.(string) }

func phoneRule(launcher string) rule {
	return rule{
		{"Name", RuleName},
		{"Description", "Lets a phone on the home network be the remote of TiviLauncher."},
		{"ApplicationName", launcher},
		{"Protocol", protocolTCP}, // before the port, which depends on it
		{"LocalPorts", strconv.Itoa(programs.PhonePort)},
		{"RemoteAddresses", "LocalSubnet"},
		{"Direction", inbound},
		{"Profiles", privateNetwork},
		{"Action", allow},
		{"Enabled", true},
	}
}

func castRule(receiver string) rule {
	return rule{
		{"Name", castRuleName},
		{"Description", "Lets an iPhone, an iPad or a Mac on the home network show its screen with TiviLauncher."},
		{"ApplicationName", receiver},
		{"Protocol", protocolAny},
		{"RemoteAddresses", "LocalSubnet"},
		{"Direction", inbound},
		{"Profiles", privateNetwork},
		{"Action", allow},
		{"Enabled", true},
	}
}

func withRule(r rule, action func(rule *ole.IDispatch) error) error {
	return automation.With("HNetCfg.FWRule", func(rule *ole.IDispatch) error {
		for _, property := range r {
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
