package firewall

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fake puts a script for ufw and files of its own: the real ones are never touched.
func fake(t *testing.T) (log string) {
	t.Helper()
	dir := t.TempDir()
	was := []string{ufw, conf, rules, opened}
	t.Cleanup(func() { ufw, conf, rules, opened = was[0], was[1], was[2], was[3] })
	ufw, conf, rules, opened = filepath.Join(dir, "ufw"), filepath.Join(dir, "ufw.conf"), filepath.Join(dir, "user.rules"), filepath.Join(dir, "lib", "firewall")
	log = filepath.Join(dir, "log")
	if err := os.WriteFile(ufw, []byte("#!/bin/sh\necho \"$@\" >> '"+log+"'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return log
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func allowed(t *testing.T, want bool) {
	t.Helper()
	if got, err := Allowed("/x"); got != want || err != nil {
		t.Errorf("allowed: %v, %v, want %v", got, err, want)
	}
}

func TestInactive(t *testing.T) {
	log := fake(t)
	allowed(t, true) // not installed
	write(t, conf, "ENABLED=no\n")
	allowed(t, true)
	if err := Allow("/x"); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(log); err == nil {
		t.Error("ufw was run")
	}
}

func TestActive(t *testing.T) {
	log := fake(t)
	write(t, conf, "# ufw.conf\nENABLED=yes\n")
	write(t, rules, "")
	allowed(t, false)
	if err := Allow("/x"); err != nil {
		t.Fatal(err)
	}
	said, _ := os.ReadFile(log)
	if !strings.Contains(string(said), "allow proto tcp from 192.168.0.0/16 to any port 8443 comment "+RuleName) {
		t.Errorf("ran %s", said)
	}
	var lines string
	for _, from := range homeNetworks {
		lines += "### tuple ### allow tcp 8443 0.0.0.0/0 any " + from + " in comment=54\n"
	}
	write(t, rules, lines)
	allowed(t, true)
	if os.Geteuid() != 0 {
		// Unreadable rules: the mark of Allow counts, until they change.
		if err := os.Chmod(rules, 0); err != nil {
			t.Fatal(err)
		}
		past := time.Now().Add(-time.Hour)
		if err := os.Chtimes(rules, past, past); err != nil {
			t.Fatal(err)
		}
		allowed(t, true)
		later := time.Now().Add(time.Hour)
		if err := os.Chtimes(rules, later, later); err != nil {
			t.Fatal(err)
		}
		allowed(t, false)
	}
	if err := Remove(); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(opened); err == nil {
		t.Error("the mark stays")
	}
	if said, _ = os.ReadFile(log); !strings.Contains(string(said), "delete allow proto tcp from 10.0.0.0/8") {
		t.Errorf("ran %s", said)
	}
}
