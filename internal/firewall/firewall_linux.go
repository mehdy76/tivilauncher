// Package firewall lets phones reach the launcher through ufw, the firewall of
// Ubuntu. Ubuntu ships it inactive: then there is nothing to open.
package firewall

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"tivilauncher/internal/programs"
)

// RuleName is the comment of the rules in ufw.
const RuleName = "TiviLauncher phone remote"

// homeNetworks are the private ones: nothing comes from the Internet, and the
// rules stay right when the address of the PC changes.
var homeNetworks = []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"}

var (
	ufw   = "/usr/sbin/ufw"
	conf  = "/etc/ufw/ufw.conf"
	rules = "/etc/ufw/user.rules"
	// opened tells the launcher, which may not read the rules, that they are there.
	opened = "/var/lib/tivilauncher/firewall"
)

// Allow lets the phones of the local network reach the launcher. ufw knows
// ports, not programs, so launcher is not used. It needs an administrator.
func Allow(string) error {
	on, err := active()
	if err != nil || !on {
		return err
	}
	for _, from := range homeNetworks {
		if err := run(append(rule(from), "comment", RuleName)...); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(opened), 0o755); err != nil {
		return err
	}
	return os.WriteFile(opened, []byte(RuleName+"\n"), 0o644)
}

// Allowed reports whether phones get in. Anybody may ask. Who may not read the
// rules relies on Allow having run, and on the rules not having changed since.
func Allowed(string) (bool, error) {
	on, err := active()
	if err != nil || !on {
		return !on && err == nil, err
	}
	data, err := os.ReadFile(rules)
	if err == nil {
		return hasRules(string(data)), nil
	}
	if !errors.Is(err, fs.ErrPermission) {
		return false, err
	}
	mark, err := os.Stat(opened)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	changed, err := os.Stat(rules)
	if err != nil {
		return false, err
	}
	return !changed.ModTime().After(mark.ModTime()), nil
}

// Remove undoes Allow. It succeeds when there is nothing to remove.
func Remove() error {
	if _, err := os.Stat(ufw); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var errs []error
	for _, from := range homeNetworks {
		errs = append(errs, run(append([]string{"delete"}, rule(from)...)...))
	}
	if err := os.Remove(opened); !errors.Is(err, fs.ErrNotExist) {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func rule(from string) []string {
	return []string{"allow", "proto", "tcp", "from", from, "to", "any", "port", strconv.Itoa(programs.PhonePort)}
}

// active reads the setting of ufw, which anybody may.
func active() (bool, error) {
	data, err := os.ReadFile(conf)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil // not installed
	}
	if err != nil {
		return false, err
	}
	for line := range strings.Lines(string(data)) {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), "ENABLED="); ok {
			return strings.EqualFold(strings.Trim(value, `"'`), "yes"), nil
		}
	}
	return false, nil
}

// hasRules looks for the line that ufw writes above each of its rules.
func hasRules(text string) bool {
	port := " " + strconv.Itoa(programs.PhonePort) + " "
	found := 0
	for _, from := range homeNetworks {
		for line := range strings.Lines(text) {
			if strings.HasPrefix(line, "### tuple ### allow tcp ") && strings.Contains(line, port) && strings.Contains(line, " "+from+" ") {
				found++
				break
			}
		}
	}
	return found == len(homeNetworks)
}

func run(args ...string) error {
	out, err := exec.Command(ufw, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("ufw %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}
