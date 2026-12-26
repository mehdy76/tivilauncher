package shell

import (
	"errors"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// A key of its own: these tests must never touch the real setting.
func testSetting(t *testing.T) setting {
	t.Helper()
	s := setting{`Software\TiviLauncherTest`}
	t.Cleanup(func() { _ = registry.DeleteKey(registry.CURRENT_USER, s.path) })
	return s
}

func TestSetting(t *testing.T) {
	s := testSetting(t)
	expect := func(want string) {
		t.Helper()
		if got, err := s.get(); err != nil || got != want {
			t.Fatalf("value = %q, %v, want %q", got, err, want)
		}
	}
	expect("")
	if err := s.clear(); err != nil {
		t.Fatalf("clearing nothing: %v", err)
	}
	ours := command(`C:\Program Files\TiviLauncher`)
	for range 2 {
		if err := s.set(ours); err != nil {
			t.Fatal(err)
		}
	}
	expect(ours)

	yes := func() bool { return true }
	failure := errors.New("no desktop")
	err := s.suspended(yes, func() error { expect(""); return failure })
	if !errors.Is(err, failure) {
		t.Errorf("error = %v", err)
	}
	expect(ours) // back even after a failure

	if err := s.suspended(func() bool { return false }, func() error { return nil }); err != nil {
		t.Error(err)
	}
	expect("") // uninstalled meanwhile
	if err := s.set(ours); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if err := s.clear(); err != nil {
			t.Fatal(err)
		}
	}
	expect("")
	if err := s.suspended(yes, func() error { return nil }); err != nil {
		t.Error(err)
	}
	expect("") // not installed: nothing to put back
}

func TestIsOurs(t *testing.T) {
	for value, want := range map[string]bool{
		command(`C:\Program Files\TiviLauncher`): true, "": false, "explorer.exe": false, `C:\kodi\kodi.exe`: false,
	} {
		if isOurs(value) != want {
			t.Errorf("isOurs(%q) = %v", value, !want)
		}
	}
}

func TestCheckRescue(t *testing.T) {
	tv, admin := account{"TV", "S-1"}, account{"Admin", "S-2"}
	if checkRescue(tv, []account{tv}) == nil || checkRescue(tv, nil) == nil {
		t.Error("accepted without a rescue account")
	}
	if err := checkRescue(tv, []account{tv, admin}); err != nil {
		t.Error(err)
	}
}

func TestAccounts(t *testing.T) {
	me, err := currentAccount()
	if err != nil || me.name == "" {
		t.Fatalf("current account: %+v, %v", me, err)
	}
	if user, err := sessionUser(); err != nil {
		t.Errorf("session user %q, %v", user, err)
	}
	if _, err := administrators(); err != nil {
		t.Error(err)
	}
	if isEnabled("no such account") {
		t.Error("an unknown account is enabled")
	}
}
