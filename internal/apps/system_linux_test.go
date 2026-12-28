package apps

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"tivilauncher/internal/config"
)

func TestInstalled(t *testing.T) {
	dir := t.TempDir()
	text := filepath.Join(dir, "notes")
	if err := os.WriteFile(text, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APPS_TEST_BIN", "/bin")
	sys := newSystem()
	for exe, want := range map[string]bool{"sh": true, "/bin/sh": true, "$APPS_TEST_BIN/sh": true, "nope-nope": false, "/nope": false, "/bin": false, text: false} {
		if got := sys.installed(config.App{Exe: exe}); got != want {
			t.Errorf("%s: %v", exe, got)
		}
	}
	if got := exePath(config.App{Exe: "sh"}); !filepath.IsAbs(got) {
		t.Errorf("sh is at %s", got)
	}
}

// tree starts a shell that leaves three programs behind it, one in a session of its own
// whose parent has exited, and returns their numbers once they run.
func tree(t *testing.T, sys system, id string) (process, []int) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "pids")
	script := `sleep 300 & echo $! >>"$0"; (setsid sh -c 'echo $$ >>"$0"; exec sleep 300' "$0" &); (sleep 300 & echo $! >>"$0"); wait`
	p, err := sys.start(config.App{ID: id, Exe: "sh", Args: []string{"-c", script, file}})
	if err != nil {
		t.Fatal(err)
	}
	var pids []int
	if !wait(func() bool {
		pids = numbers(file)
		return len(pids) == 3
	}, 5*time.Second) {
		t.Fatalf("started %v", pids)
	}
	return p, pids
}

func numbers(file string) (list []int) {
	text, _ := os.ReadFile(file)
	for _, field := range strings.Fields(string(text)) {
		n, _ := strconv.Atoi(field)
		list = append(list, n)
	}
	return list
}

func alive(pid int) bool {
	p, err := processInfo(pid)
	return err == nil && !p.dead
}

func TestKillEndsWholeTree(t *testing.T) {
	sys := newSystem().(*linuxSystem)
	p, pids := tree(t, sys, "tree")
	theOther, others := tree(t, sys, "other")
	if p.exited() || !slices.ContainsFunc(pids, alive) {
		t.Fatal("not running")
	}
	for _, pid := range pids {
		if m := matchProcess(pid, "tree", "/nope", sys.keepers()); m != matches {
			t.Errorf("%d is not found below its keeper: %v", pid, m)
		}
		if m := matchProcess(pid, "other", "/nope", sys.keepers()); m != other {
			t.Errorf("%d is another application: %v", pid, m)
		}
	}
	start := time.Now()
	p.kill()
	if slices.ContainsFunc(pids, alive) || !p.exited() {
		t.Error("something survived")
	}
	t.Logf("ended in %v", time.Since(start))
	if !slices.ContainsFunc(others, alive) || theOther.exited() {
		t.Error("the other application was ended too")
	}
	theOther.kill()
	p.kill() // harmless
}

func TestExitedButNotWhatItStarted(t *testing.T) {
	p, err := newSystem().start(config.App{ID: "a", Exe: "sh", Args: []string{"-c", "sleep 300 &"}})
	if err != nil {
		t.Fatal(err)
	}
	kept := p.(*keptProcess)
	if !wait(p.exited, 5*time.Second) || !kept.running() {
		t.Errorf("exited %v, running %v", p.exited(), kept.running())
	}
	p.kill()
	if kept.running() {
		t.Error("still running")
	}
}

func TestStartFailure(t *testing.T) {
	_, err := newSystem().start(config.App{Exe: "/nope/nope"})
	if err == nil || !strings.Contains(err.Error(), "no such file") {
		t.Errorf("a missing program: %v", err)
	}
}

// TestLauncherGone checks that applications end with the launcher, even when it is ended
// by force, but not Steam. The launcher is this test, started again.
func TestLauncherGone(t *testing.T) {
	const variable = "APPS_TEST_LAUNCHER"
	if file := os.Getenv(variable); file != "" {
		for i, app := range []config.App{{ID: "a", Exe: "/bin/sh"}, {ID: "steam", Exe: filepath.Join(filepath.Dir(file), "steam")}} {
			app.Args = []string{"-c", `sleep 300 & echo $! >>"$0"; wait`, file}
			if _, err := newSystem().start(app); err != nil {
				t.Fatal(err)
			}
			for len(numbers(file)) != i+1 {
				time.Sleep(10 * time.Millisecond)
			}
		}
		select {}
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "pids")
	if err := os.Symlink("/bin/sh", filepath.Join(dir, "steam")); err != nil {
		t.Fatal(err)
	}
	launcher := exec.Command("/proc/self/exe", "-test.run=^TestLauncherGone$")
	launcher.Env = append(os.Environ(), variable+"="+file)
	if err := launcher.Start(); err != nil {
		t.Fatal(err)
	}
	if !wait(func() bool { return len(numbers(file)) == 2 }, 10*time.Second) {
		t.Fatal("not started")
	}
	_ = launcher.Process.Kill()
	_ = launcher.Wait()
	usual, steam := numbers(file)[0], numbers(file)[1]
	if !wait(func() bool { return !alive(usual) }, 5*time.Second) {
		t.Error("the application outlives the launcher")
	}
	time.Sleep(200 * time.Millisecond)
	if !alive(steam) {
		t.Error("Steam ended with the launcher")
	}
	if p, err := processInfo(steam); err == nil {
		killUnder(p, true)
	}
}

func TestOwner(t *testing.T) {
	command := exec.Command("sh", "-c", "sleep 300 & sleep 300; true")
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = command.Wait() }()
	p, err := processInfo(command.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	if !wait(func() bool { return len(descendants(p.pid, processes())) == 2 }, 5*time.Second) {
		t.Fatal("not started")
	}
	children := descendants(p.pid, processes())
	owner := &ownerProcess{p}
	stranger := &ownerProcess{info{pid: p.pid, started: p.started + 1}}
	if owner.exited() || !stranger.exited() || !(&ownerProcess{}).exited() {
		t.Error("exited is wrong")
	}
	stranger.kill()
	if owner.exited() {
		t.Fatal("a process that took the number of another one was ended")
	}
	owner.kill()
	if !owner.exited() || slices.ContainsFunc(children, func(c info) bool { return alive(c.pid) }) {
		t.Error("something survived")
	}
}

func TestNamed(t *testing.T) {
	for _, c := range []struct {
		class []string
		app   config.App
		want  bool
	}{
		{[]string{"vacuumtube", "VacuumTube"}, config.App{Exe: "/opt/VacuumTube/vacuumtube"}, true},
		{[]string{"vacuumtube", "VacuumTube"}, config.App{Exe: "/var/lib/flatpak/exports/bin/rocks.shy.VacuumTube"}, true},
		{[]string{"x", "org.jellyfin.JellyfinDesktop"}, config.App{Exe: "/usr/bin/flatpak", Args: []string{"run", "--command=a", "org.jellyfin.JellyfinDesktop", "--tv"}}, true},
		{[]string{"xterm", "XTerm"}, config.App{Exe: "/opt/VacuumTube/vacuumtube"}, false},
		{nil, config.App{Exe: "vacuumtube"}, false},
	} {
		if got := named(c.class, c.app); got != c.want {
			t.Errorf("%v of %+v: %v", c.class, c.app, got)
		}
	}
}

func TestIsSandbox(t *testing.T) {
	const user = "0::/user.slice/user-1000.slice/user@1000.service/app.slice/"
	for _, c := range []struct {
		group, id string
		want      bool
	}{
		{user + "app-flatpak-rocks.shy.VacuumTube-4242.scope\n", "rocks.shy.VacuumTube", true},
		{user + `app-flatpak-com.github.iwalton3.jellyfin\x2dmedia\x2dplayer-7.scope`, "com.github.iwalton3.jellyfin-media-player", true},
		{user + "app-flatpak-rocks.shy.VacuumTube2-4242.scope\n", "rocks.shy.VacuumTube", false},
		{"0::/\n", "rocks.shy.VacuumTube", false},
	} {
		if got := isSandbox(c.group, c.id); got != c.want {
			t.Errorf("%s in %s: %v", c.id, c.group, got)
		}
	}
}

func TestOfSteam(t *testing.T) {
	for image, want := range map[string]bool{
		"/home/tv/.local/share/Steam/ubuntu12_32/steam":                  true,
		"/home/tv/.local/share/Steam/steamrt64/steam":                    true,
		"/home/tv/.steam/debian-installation/ubuntu12_64/steamwebhelper": true,
		"/home/tv/.local/share/Steam/steamapps/common/Game/game":         false,
		"/usr/bin/bash": false,
		"/opt/steam":    false,
		"":              false,
	} {
		if got := ofSteam(image); got != want {
			t.Errorf("%s: %v", image, got)
		}
	}
}

func TestIsGame(t *testing.T) {
	const reaper = "/home/tv/.local/share/Steam/ubuntu12_32/reaper"
	for _, c := range []struct {
		args []string
		want bool
	}{
		{[]string{reaper, "SteamLaunch", "AppId=570", "--", "dota.sh"}, true},
		{[]string{reaper, "SteamLaunch", "AppId=0", "--", "x"}, false},
		{[]string{"steam", "-bigpicture", "steam://open/bigpicture"}, false},
		{nil, false},
	} {
		if got := isGame(c.args); got != c.want {
			t.Errorf("%q: %v", c.args, got)
		}
	}
}
