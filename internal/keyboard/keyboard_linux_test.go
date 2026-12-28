package keyboard

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jezek/xgb/xproto"

	"tivilauncher/internal/remote"
	"tivilauncher/internal/x11"
)

func TestEveryNamedKeyHasACode(t *testing.T) {
	for _, key := range remote.AllKeys() {
		if _, known := x11.KeyCode(key); !known {
			t.Errorf("no code for %v", key)
		}
	}
	for key, want := range map[remote.Key]xproto.Keycode{remote.KeyF24: 202, remote.KeyF23: 201, remote.KeyF21: 199, remote.KeyF20: 198} {
		if code, _ := x11.KeyCode(key); code != want {
			t.Errorf("%v is %d, not the %d of the bridge", key, code, want)
		}
	}
}

func TestNewLayout(t *testing.T) {
	l := newLayout(8, 4, []xproto.Keysym{
		0, 0, 0, 0,
		'a', 'A', 0, 0,
		'b', 0, 0, 0,
		0xE9, '2', '~', 0, // é
		0xFF0D, 0, 0, 0, // Return
		0, 0, 0, 0,
	})
	want := map[rune]stroke{'a': {9, false}, 'A': {9, true}, 'b': {10, false}, 'B': {10, true}, 'é': {11, false}, '2': {11, true}}
	if !maps.Equal(l.strokes, want) {
		t.Errorf("%v", l.strokes)
	}
	if !slices.Equal(l.spare, []xproto.Keycode{13, 8}) || l.width != 4 {
		t.Errorf("spare %v, width %d", l.spare, l.width)
	}
}

func TestSplit(t *testing.T) {
	known := map[rune]stroke{'a': {code: 9}}
	for text, want := range map[string]string{"aaa": "aaa", "aéàa": "aéàa", "éàéùaé": "éàé|ùaé", "é": "é"} {
		var parts []string
		for _, part := range split([]rune(text), known, 2) {
			parts = append(parts, string(part))
		}
		if got := strings.Join(parts, "|"); got != want {
			t.Errorf("%s: %s", text, got)
		}
	}
}

func TestTypeRefusesControls(t *testing.T) {
	if Type("a\nb") == nil || Type("\x7F") == nil {
		t.Error("accepted")
	}
}

func TestLiveType(t *testing.T) {
	if os.Getenv("DISPLAY") == "" || os.Getenv("TIVILAUNCHER_X11_TESTS") != "1" {
		t.Skip("set TIVILAUNCHER_X11_TESTS=1 on a display of their own, with openbox")
	}
	c, err := x11.Shared()
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "typed")
	terminal := exec.Command("xterm", "-u8", "-class", "TypeTest", "-e", "cat >'"+file+"'")
	if err := terminal.Start(); err != nil {
		t.Skip(err)
	}
	defer func() { _ = terminal.Process.Kill(); _ = terminal.Wait() }()
	for deadline := time.Now().Add(10 * time.Second); !slices.Contains(c.Class(c.Active()), "TypeTest"); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the terminal does not have the keyboard")
		}
	}
	time.Sleep(300 * time.Millisecond)
	before, _ := readLayout(c)
	lines := []string{
		"Hello, World! 42 @#{}",
		"Été à Noël, ça coûte 12 €",
		"Привет 日本語 😀 œuvre",
		"абвгдежзийклмнопрстуфхцчшщъыьэюя αβγδεζηθ", // more than there are spare keys
	}
	enter := func() { _ = Send(remote.KeyEnter, true); _ = Send(remote.KeyEnter, false) }
	for i, line := range lines {
		if i == 1 { // with CapsLock lit
			_ = tap(c, stroke{code: capsLockCode})
		}
		if err := Type(line); err != nil {
			t.Error(err)
		}
		if i == 1 {
			if p, _ := xproto.QueryPointer(c.Conn, c.Root).Reply(); p.Mask&xproto.ModMaskLock == 0 {
				t.Error("CapsLock was not given back")
			}
			_ = tap(c, stroke{code: capsLockCode})
		}
		enter()
	}
	want, got := strings.Join(lines, "\n")+"\n", ""
	for deadline := time.Now().Add(3 * time.Second); got != want && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		text, _ := os.ReadFile(file)
		got = string(text)
	}
	if got != want {
		t.Errorf("typed %q\ninstead of %q", got, want)
	}
	after, _ := readLayout(c)
	if !maps.Equal(before.strokes, after.strokes) || !slices.Equal(before.spare, after.spare) {
		t.Errorf("the keymap is not the same: %d spare keys instead of %d", len(after.spare), len(before.spare))
	}

	_ = Send(remote.KeyLeft, true)
	time.AfterFunc(200*time.Millisecond, func() { _ = Send(remote.KeyLeft, false) })
	start := time.Now()
	WaitReleased(2 * time.Second)
	if took := time.Since(start); took < 150*time.Millisecond || took > time.Second {
		t.Errorf("waited %v", took)
	}
}
