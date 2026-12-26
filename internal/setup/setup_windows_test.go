package setup

import (
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

func decode(t *testing.T, document []byte) string {
	t.Helper()
	if len(document) < 2 || document[0] != 0xFF || document[1] != 0xFE {
		t.Fatal("missing UTF-16 byte order mark")
	}
	units := make([]uint16, len(document)/2-1)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(document[2+2*i:])
	}
	return string(utf16.Decode(units))
}

func TestTaskDocument(t *testing.T) {
	document, err := taskSpec{"R&D", true, "S-1-5-21-1", "HighestAvailable", `C:\R&D\a.exe`, `--log-dir "C:\R&D\logs"`}.render()
	if err != nil {
		t.Fatal(err)
	}
	var task struct {
		UserID    string `xml:"Triggers>LogonTrigger>UserId"`
		RunLevel  string `xml:"Principals>Principal>RunLevel"`
		Command   string `xml:"Actions>Exec>Command"`
		Arguments string `xml:"Actions>Exec>Arguments"`
	}
	decoder := xml.NewDecoder(strings.NewReader(decode(t, document)))
	decoder.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	if err := decoder.Decode(&task); err != nil {
		t.Fatal(err)
	}
	if task.UserID != "S-1-5-21-1" || task.RunLevel != "HighestAvailable" ||
		task.Command != `C:\R&D\a.exe` || task.Arguments != `--log-dir "C:\R&D\logs"` {
		t.Errorf("task = %+v", task)
	}
}

func TestUserSID(t *testing.T) {
	current, err := userSID("")
	if err != nil || !strings.HasPrefix(current, "S-1-5-21-") && !strings.HasPrefix(current, "S-1-12-") {
		t.Errorf("current user = %q, %v", current, err)
	}
	if _, err := userSID("no such account"); err == nil {
		t.Error("unknown account accepted")
	}
	if _, err := userSID("S-1-5-32-544"); err == nil {
		t.Error("a group was accepted")
	}
}

func TestReplaceFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.exe")
	for _, content := range []string{"one", "two"} {
		if err := replaceFile(path, []byte(content)); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(path); string(got) != content {
			t.Errorf("content = %q", got)
		}
	}
	if left, _ := filepath.Glob(path + ".*"); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestSetupNeedsElevation(t *testing.T) {
	if windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("elevated: would really install")
	}
	for name, action := range map[string]func(Options) error{"install": Install, "uninstall": Uninstall, "stop": Stop, "start": Start} {
		if err := action(Options{Out: io.Discard}); err == nil || !strings.Contains(err.Error(), "administrator") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

// Asks the real Task Scheduler to accept the document, under a throwaway name
// and without the elevation that the test does not have.
func TestSchedulerAcceptsDocument(t *testing.T) {
	for _, logon := range []bool{true, false} {
		t.Run(fmt.Sprintf("logon=%v", logon), func(t *testing.T) { schedulerAccepts(t, logon) })
	}
}

func schedulerAccepts(t *testing.T, logon bool) {
	sid, err := userSID("")
	if err != nil {
		t.Fatal(err)
	}
	document, err := taskSpec{"test", logon, sid, "LeastPrivilege", `C:\Windows\System32\where.exe`, `--log-dir "x y"`}.render()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "task.xml")
	if err := os.WriteFile(path, document, 0o600); err != nil {
		t.Fatal(err)
	}
	const name = "TiviLauncherSetupTest"
	out, err := exec.Command("schtasks", "/Create", "/TN", name, "/XML", path, "/F").CombinedOutput()
	if err != nil {
		if !windows.GetCurrentProcessToken().IsElevated() {
			t.Skipf("registration refused without elevation: %s", out)
		}
		t.Fatalf("%v: %s", err, out)
	}
	if out, err := exec.Command("schtasks", "/Delete", "/TN", name, "/F").CombinedOutput(); err != nil {
		t.Errorf("cleanup: %v: %s", err, out)
	}
}

func TestReplaceARunningProgram(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "running.exe")
	system, err := windows.GetSystemDirectory()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(system, "PING.EXE"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(path, "-n", "30", "127.0.0.1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if err := replaceFile(path, []byte("new")); err != nil {
		t.Error(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "new" {
		t.Error("not replaced")
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	removeReplaced(dir)
	if files, _ := filepath.Glob(filepath.Join(dir, "*")); len(files) != 1 {
		t.Errorf("left: %v", files)
	}
}

func TestReasonsSurviveTheExitCode(t *testing.T) {
	for _, want := range exitCodes {
		if got := Reason(uint32(ExitCode(fmt.Errorf("context: %w", want)))); !errors.Is(got, want) {
			t.Errorf("%v became %v", want, got)
		}
	}
	if Reason(uint32(ExitCode(nil))) != nil || Reason(uint32(ExitCode(errors.New("other")))) == nil || Reason(2) == nil {
		t.Error("success and failure mixed up")
	}
}

func TestCreateShortcut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "é.lnk")
	if err := createShortcut(path, filepath.Join(t.TempDir(), "a.exe")); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Size() == 0 {
		t.Errorf("no shortcut: %v", err)
	}
}

func TestRemoveRunningProgram(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.exe")
	if later, err := removeProgram(path); later || err != nil {
		t.Errorf("missing file: %v, %v", later, err)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if later, err := removeProgram(path); later || err != nil {
		t.Errorf("idle file: %v, %v", later, err)
	}
}

func TestReadingOf(t *testing.T) {
	for name, c := range map[string]struct {
		serves, tracing, mayTrace, packaged bool
		want                                reading
	}{
		"driver":                       {true, false, false, true, readable},
		"driver, trace accepted":       {true, false, true, true, readable}, // it stays off
		"trace already on":             {false, true, false, false, readable},
		"no driver, trace accepted":    {false, false, true, false, enableTrace},
		"driver waits, trace accepted": {false, false, true, true, enableTrace},
		"driver waits, trace refused":  {false, false, false, true, awaitRestart},
		"driver failed, trace refused": {false, false, false, false, unreadable},
	} {
		if got := readingOf(c.serves, c.tracing, c.mayTrace, c.packaged); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
