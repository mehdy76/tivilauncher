package shell

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testMachine(t *testing.T, files map[string]string) machine {
	t.Helper()
	last := session{"ubuntu", "wayland"}
	m := machine{root: t.TempDir(), session: func(_ string, wanted session) (session, error) {
		before := last
		if wanted.Name != "" {
			last = wanted
		}
		return before, nil
	}}
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(m.path(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(m.path(name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

func (m machine) text(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(m.path(name))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(data)
}

func TestLightDM(t *testing.T) {
	m := testMachine(t, map[string]string{
		chosenFile:                    "/usr/sbin/lightdm\n",
		lightdmDir + "/10-other.conf": "[Seat:*]\nautologin-user=tv\n",
	})
	for range 2 {
		if err := m.enable("tv"); err != nil {
			t.Fatal(err)
		}
	}
	text := m.text(t, lightdmFile)
	for _, want := range []string{"[Seat:*]\n", "autologin-user=tv\n", "autologin-session=tivilauncher\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is not in\n%s", want, text)
		}
	}
	if state, err := m.read(); err != nil || state.User != "tv" {
		t.Errorf("%+v, %v", state, err)
	}
	if err := m.enable("other"); !errors.Is(err, ErrOtherShell) {
		t.Errorf("a second account: %v", err)
	}
	for range 2 {
		if err := m.disable(); err != nil {
			t.Fatal(err)
		}
	}
	if m.text(t, lightdmFile) != "" || m.text(t, stateFile) != "" {
		t.Error("something is left")
	}
}

func TestLightDMOfSomebodyElse(t *testing.T) {
	for file, user := range map[string]string{lightdmMain: "tv", lightdmDir + "/10-other.conf": "kid"} {
		m := testMachine(t, map[string]string{chosenFile: "/usr/sbin/lightdm\n", file: "[Seat:*]\nautologin-user=" + user + "\n"})
		if err := m.enable("tv"); !errors.Is(err, ErrOtherShell) {
			t.Errorf("%s: %v", file, err)
		}
		if m.text(t, lightdmFile) != "" || m.text(t, stateFile) != "" {
			t.Errorf("%s: something was written", file)
		}
	}
}

func TestGDM(t *testing.T) {
	for name, before := range map[string]string{
		"as installed": "# GDM\n\n[daemon]\n# WaylandEnable=false\n#  AutomaticLoginEnable = true\n\n[security]\nAutomaticLogin=x\n",
		"same account": "[daemon]\nAutomaticLoginEnable = true\nAutomaticLogin = tv\n[debug]\n",
		"off":          "[daemon]\nAutomaticLoginEnable=false\nAutomaticLogin=kid\n",
	} {
		t.Run(name, func(t *testing.T) {
			m := testMachine(t, map[string]string{chosenFile: "/usr/sbin/gdm3\n", gdmFile: before})
			if err := m.enable("tv"); err != nil {
				t.Fatal(err)
			}
			lines, _ := readLines(m.path(gdmFile))
			if valueOf(lines, gdmUser) != "tv" || valueOf(lines, gdmEnable) != "true" {
				t.Errorf("wrote\n%s", m.text(t, gdmFile))
			}
			if now, _ := m.session("tv", session{}); now != (session{sessionName, "x11"}) {
				t.Errorf("session %+v", now)
			}
			if err := m.disable(); err != nil {
				t.Fatal(err)
			}
			if after := m.text(t, gdmFile); after != before {
				t.Errorf("left\n%s", after)
			}
			if now, _ := m.session("tv", session{}); now.Name != "ubuntu" {
				t.Errorf("session %+v", now)
			}
		})
	}
	m := testMachine(t, map[string]string{chosenFile: "/usr/sbin/gdm3\n", gdmFile: "[daemon]\nAutomaticLoginEnable=true\nAutomaticLogin=kid\n"})
	if err := m.enable("tv"); !errors.Is(err, ErrOtherShell) {
		t.Errorf("a login of somebody else: %v", err)
	}
}

func TestOtherLoginScreen(t *testing.T) {
	for _, files := range []map[string]string{nil, {chosenFile: "/usr/bin/sddm\n"}} {
		if err := testMachine(t, files).enable("tv"); !errors.Is(err, ErrNoLoginScreen) {
			t.Errorf("%v", err)
		}
	}
	m := testMachine(t, map[string]string{chosenFile: "/usr/sbin/lightdm\n"})
	if m.enable("a\nautologin-guest=true") == nil {
		t.Error("a name with two lines")
	}
}

func TestIsDesktop(t *testing.T) {
	for names, want := range map[string]bool{"": false, "TiviLauncher": false, "ubuntu:GNOME": true, "KDE": true} {
		if isDesktop(names) != want {
			t.Errorf("isDesktop(%q) = %v", names, !want)
		}
	}
}
