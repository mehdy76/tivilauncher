package mpv

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeList is what --list-options of an mpv of 2023 says, in part.
const fakeList = ` --focus-on-open                  Flag (default: yes)
 --load-osd-console               Flag (default: yes)
 --wid                            Integer (default: -1)`

// TestMain is also the mpv that the tests start: a socket that answers.
func TestMain(m *testing.M) {
	if os.Getenv("MPV_TEST_FAKE") == "" {
		os.Exit(m.Run())
	}
	if slices.Contains(os.Args, "--list-options") {
		fmt.Println(fakeList)
		return
	}
	socket := ""
	for _, arg := range os.Args[1:] {
		if value, ok := strings.CutPrefix(arg, "--input-ipc-server="); ok {
			socket = value
		}
	}
	listener, err := net.Listen("unix", socket)
	if err != nil {
		os.Exit(1)
	}
	conn, err := listener.Accept()
	if err != nil {
		os.Exit(1)
	}
	lines := bufio.NewScanner(conn)
	out := json.NewEncoder(conn)
	for lines.Scan() {
		var order struct {
			Command []any `json:"command"`
			Request int   `json:"request_id"`
		}
		if json.Unmarshal(lines.Bytes(), &order) != nil {
			os.Exit(1)
		}
		answer := map[string]any{"request_id": order.Request, "error": "success"}
		switch order.Command[0] {
		case "quit":
			os.Exit(0)
		case "get_property":
			switch order.Command[1] {
			case "args":
				answer["data"] = os.Args[1:]
			case "environment":
				answer["data"] = os.Getenv("WAYLAND_DISPLAY") + os.Getenv("MPV_HOME")
			default:
				answer["error"] = "property not found"
			}
		case "observe_property":
			_ = out.Encode(map[string]any{"event": "property-change", "name": order.Command[2], "data": 42})
		}
		_ = out.Encode(answer)
	}
}

func fake(t *testing.T, told func(Event), extra ...string) *Process {
	t.Helper()
	runtime, err := os.MkdirTemp("", "mpv") // short: the path of a socket is limited
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(runtime) })
	t.Setenv("XDG_RUNTIME_DIR", runtime)
	t.Setenv("MPV_TEST_FAKE", "1")
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	t.Setenv("MPV_HOME", "/home/somebody")
	p, err := Start(os.Args[0], 77, told, extra...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

func TestProcess(t *testing.T) {
	events := make(chan Event, 10)
	p := fake(t, func(e Event) { events <- e }, "--media-controls=no", "--ao=null")
	folder := filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "tivilauncher")
	if info, err := os.Stat(folder); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("folder: %v, %v", info, err)
	}
	var args []string
	if err := p.Get("args", &args); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"--no-config", "--wid=77", "--ytdl=no", "--load-scripts=no", "--access-references=no",
		"--demuxer-lavf-o=protocol_whitelist=file", "--focus-on-open=no", "--load-osd-console=no", "--ao=null",
		"--input-ipc-server=" + folder,
	} {
		if !slices.ContainsFunc(args, func(a string) bool { return a == want || strings.HasPrefix(a, want+"/") }) {
			t.Errorf("no %s in %q", want, args)
		}
	}
	for _, a := range args {
		if strings.HasPrefix(a, "--load-select") || strings.HasPrefix(a, "--focus-on=") || strings.Contains(a, "d3d11") || strings.HasPrefix(a, "--media-controls") {
			t.Errorf("%s: this mpv does not know it", a)
		}
	}
	var environment string
	if err := p.Get("environment", &environment); err != nil || environment != "" {
		t.Errorf("%q, %v", environment, err)
	}
	if err := p.Observe("volume"); err != nil {
		t.Fatal(err)
	}
	select {
	case e := <-events:
		if e.Name != "volume" || string(e.Data) != "42" {
			t.Errorf("%+v", e)
		}
	case <-time.After(5 * time.Second):
		t.Error("not told")
	}
	if err := p.Get("nothing", &environment); err == nil {
		t.Error("read a property that does not exist")
	}
	p.Close()
	<-p.Done()
	if _, err := p.Command("ignore"); err == nil {
		t.Error("an answer from an mpv that has ended")
	}
	if left, _ := os.ReadDir(folder); len(left) != 0 {
		t.Errorf("left: %v", left)
	}
}

func TestStartFailure(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	if _, err := Start(filepath.Join(t.TempDir(), "mpv"), 0, nil); err == nil {
		t.Error("no program, no error")
	}
	if _, err := Start("/bin/true", 0, nil); err == nil {
		t.Error("another program, no error")
	}
	t.Setenv("XDG_RUNTIME_DIR", "")
	if _, err := Start("/bin/true", 0, nil); err == nil {
		t.Error("no folder for the socket, no error")
	}
}
