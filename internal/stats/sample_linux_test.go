package stats

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// tree writes the files of a machine. A value starting with "->" is a link.
func tree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.Remove(path)
		var err error
		if target, ok := strings.CutPrefix(content, "->"); ok {
			err = os.Symlink(target, path)
		} else {
			err = os.WriteFile(path, []byte(content), 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

func stat(pid int, name string, parent, ticks, start int) string {
	return strconv.Itoa(pid) + " (" + name + ") S " + strconv.Itoa(parent) + " 1 1 0 -1 0 0 0 0 0 " +
		strconv.Itoa(ticks) + " 0 0 0 20 0 3 0 " + strconv.Itoa(start) + " 0 0\n"
}

func TestSampleOfFiles(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"proc/uptime":  "1000.50 1.0\n",
		"proc/stat":    "cpu  200 0 0 800 0 0 0 0\ncpu0 100 0 0 400 0 0 0 0\ncpu1 100 0 0 400 0 0 0 0\n",
		"proc/cpuinfo": "processor\t: 0\nmodel name\t: A CPU @ 2GHz\n",
		"proc/meminfo": "MemTotal: 1000 kB\nMemAvailable: 400 kB\nCached: 100 kB\nCommitted_AS: 900 kB\nCommitLimit: 2000 kB\n",
		"proc/net/route": "Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\n" +
			"wlan0\t00000000\t0101A8C0\t0003\t0\t0\t600\t00000000\n",
		"proc/self/mountinfo": "20 1 8:2 / / rw shared:1 - ext4 /dev/sda2 rw\n21 20 8:1 / /boot/efi rw - vfat /dev/sda1 rw\n" +
			"22 20 253:0 / /media/My\\040Films rw - ext4 /dev/dm-0 rw\n23 20 0:5 / /run rw - tmpfs tmpfs rw\n",
		"sys/block/sda/size":                                   "2000\n",
		"sys/block/sda/device/model":                           "Big Disk\n",
		"sys/block/sda/device/vendor":                          "ATA\n",
		"sys/block/sda/stat":                                   "1 0 100 0 1 0 200 0 0 500 0\n",
		"sys/block/sda/sda2/partition":                         "2\n",
		"sys/block/sdb/size":                                   "4000\n",
		"sys/block/sdb/device/model":                           "Other\n",
		"sys/block/sdb/sdb1/partition":                         "1\n",
		"sys/block/loop0/size":                                 "8\n",
		"sys/class/block/dm-0/slaves/sdb1":                     "",
		"sys/class/net/lo/type":                                "772\n",
		"sys/class/net/wlan0/type":                             "1\n",
		"sys/class/net/wlan0/operstate":                        "up\n",
		"sys/class/net/wlan0/device/vendor":                    "0x8086\n",
		"sys/class/net/wlan0/device/device":                    "0x0001\n",
		"sys/class/net/wlan0/wireless/x":                       "",
		"sys/class/net/wlan0/statistics/rx_bytes":              "1000\n",
		"sys/class/net/wlan0/statistics/tx_bytes":              "10\n",
		"sys/class/net/eth0/type":                              "1\n",
		"sys/class/net/eth0/operstate":                         "down\n",
		"sys/class/net/eth0/device/x":                          "",
		"sys/class/net/docker0/type":                           "1\n",
		"sys/class/drm/card0/device/vendor":                    "0x8086\n",
		"sys/class/drm/card0/device/device":                    "0x0002\n",
		"sys/class/drm/card0/device/uevent":                    "DRIVER=i915\nPCI_SLOT_NAME=0000:00:02.0\n",
		"sys/class/drm/card0-HDMI-A-1/status":                  "connected\n",
		"sys/class/drm/version":                                "drm\n",
		"sys/devices/system/cpu/cpu0/topology/core_id":         "0\n",
		"sys/devices/system/cpu/cpu1/topology/core_id":         "0\n",
		"sys/devices/system/cpu/cpu0/cpufreq/scaling_cur_freq": "1500000\n",
		"pci.ids":           "# list\n8086  Intel Corporation\n\t0001  Wireless 9000\n\t0002  Chip [UHD Graphics]\n10de  NVIDIA Corporation\n",
		"apps/vlc.desktop":  "[Desktop Entry]\nName=VLC media player\nExec=/usr/bin/vlc %U\n[Desktop Action x]\nName=No\n",
		"proc/100/stat":     stat(100, "tivilauncher", 1, 100, 500),
		"proc/100/status":   "Uid:\t1000\t1000\t1000\t1000\n",
		"proc/100/exe":      "->/usr/lib/tivilauncher/tivilauncher",
		"proc/100/statm":    "100 50 10 0 0 0 0\n",
		"proc/200/stat":     stat(200, "vlc", 100, 100, 600),
		"proc/200/status":   "Uid:\t1000\t1000\t1000\t1000\n",
		"proc/200/exe":      "->/usr/bin/vlc",
		"proc/200/statm":    "100 30 10 0 0 0 0\n",
		"proc/200/fd/5":     "->/dev/dri/renderD128",
		"proc/200/fdinfo/5": "drm-driver:\ti915\ndrm-client-id:\t7\ndrm-pdev:\t0000:00:02.0\ndrm-engine-video:\t1000000 ns\n",
		"proc/300/stat":     stat(300, "Xorg", 1, 0, 100),
		"proc/300/status":   "Uid:\t1000\t1000\t1000\t1000\n",
		"proc/300/exe":      "->/usr/lib/xorg/Xorg",
		"proc/400/stat":     stat(400, "daemon", 1, 0, 100),
		"proc/400/status":   "Uid:\t0\t0\t0\t0\n",
		"proc/500/stat":     strings.Replace(stat(500, "kworker", 2, 0, 1), "-1 0 ", "-1 2097152 ", 1),
		"proc/600/stat":     stat(600, "other", 1, 0, 1),
		"proc/600/status":   "Uid:\t1001\t1001\t1001\t1001\n",
	}
	tree(t, root, files)
	now := time.Unix(1000, 0)
	s := newSamplerOn(machine{
		proc: filepath.Join(root, "proc"), sys: filepath.Join(root, "sys"), pciIDs: filepath.Join(root, "pci.ids"),
		applications: []string{filepath.Join(root, "apps")},
		addresses:    func() map[string]string { return map[string]string{"wlan0": "192.168.1.5"} },
		space:        func(string) (uint64, uint64, bool) { return 10, 40, true },
		nvidia:       func() nvidiaCards { return nil },
		now:          func() time.Time { return now },
		self:         100, uid: 1000,
	})
	first := s.sample()
	if first.CPU.Total != nil || first.Disks[0].Read != nil || first.Networks[0].Down != nil || first.GPU.Load != nil {
		t.Errorf("rates on the first sample: %+v", first)
	}
	tree(t, root, map[string]string{
		"proc/stat":          "cpu  300 0 0 900 0 0 0 0\ncpu0 200 0 0 400 0 0 0 0\ncpu1 100 0 0 500 0 0 0 0\n",
		"sys/block/sda/stat": "1 0 300 0 1 0 200 0 0 1500 0\n",
		"sys/class/net/wlan0/statistics/rx_bytes": "5000\n",
		"proc/200/stat":     stat(200, "vlc", 100, 200, 600),
		"proc/200/fdinfo/5": "drm-driver:\ti915\ndrm-client-id:\t7\ndrm-pdev:\t0000:00:02.0\ndrm-engine-video:\t501000000 ns\n",
	})
	now = now.Add(2 * time.Second)
	got := s.sample()
	c := got.CPU
	if c.Name != "A CPU @ 2GHz" || c.Total == nil || *c.Total != 50 || !slices.Equal(c.Cores, []float64{100, 0}) || c.Physical != 1 || c.Logical != 2 || c.MHz == nil || *c.MHz != 1500 {
		t.Errorf("cpu = %+v", c)
	}
	if m := got.Memory; m == nil || m.Used != 600*1024 || *m.Cached != 100*1024 || got.Uptime != 1000 {
		t.Errorf("memory = %+v", m)
	}
	if len(got.Disks) != 2 {
		t.Fatalf("disks = %+v", got.Disks)
	}
	d := got.Disks[0]
	if d.Model != "Big Disk" || !slices.Equal(d.Drives, []string{"/"}) || *d.Size != 2000*512 || *d.Read != 200*512/2 || *d.Write != 0 || *d.Active != 50 || *d.Free != 10 {
		t.Errorf("disk = %+v", d)
	}
	if !slices.Equal(got.Disks[1].Drives, []string{"/media/My Films"}) {
		t.Errorf("volume on a volume = %+v", got.Disks[1])
	}
	if len(got.Networks) != 2 {
		t.Fatalf("networks = %+v", got.Networks)
	}
	n := got.Networks[0]
	if n.Name != "wlan0" || n.Type != "wifi" || n.Model != "Intel Wireless 9000" || !n.Connected || n.IP != "192.168.1.5" || *n.Down != 2000 || n.Link != nil {
		t.Errorf("network = %+v", n)
	}
	if g := got.GPU; g == nil || g.Name != "Intel UHD Graphics" || g.Load == nil || *g.Load != 25 || g.Dedicated != nil {
		t.Errorf("gpu = %+v", g)
	}
	refused := map[string]string{}
	for _, p := range got.Programs {
		refused[p.ID] = p.Refused
		if p.ID == "vlc" && (p.Name != "VLC media player" || p.Path != "/usr/bin/vlc" || p.CPU == nil || *p.CPU != 25 || p.GPU == nil || *p.GPU != 25 ||
			p.Memory != 20*uint64(os.Getpagesize()) || p.Threads != 3 || p.Handles != 1 || p.Age != 994) {
			t.Errorf("program = %+v", p)
		}
	}
	want := map[string]string{ownID: RefusedOwn, "vlc": "", "xorg": RefusedSystem, "daemon": RefusedSystem, "other": RefusedUser}
	if len(refused) != len(want) {
		t.Errorf("programs = %v", refused)
	}
	for id, why := range want {
		if refused[id] != why {
			t.Errorf("%s: %q, want %q", id, refused[id], why)
		}
	}
	if got.Own == nil || got.Own.Processes != 1 {
		t.Errorf("own = %+v", got.Own)
	}
}

func TestSandboxedWebViews(t *testing.T) {
	own := ownProcesses([]process{
		{id: 1, name: "tivilauncher-twitch"},
		{id: 2, parent: 1, name: "bwrap"},
		{id: 3, parent: 2, name: "WebKitWebProcess"},
		{id: 4, parent: 1, name: "bwrap"}, // of an application that it opened
		{id: 5, parent: 4, name: "vlc"},
	}, 1)
	if len(own) != 2 || !own[1] || !own[3] {
		t.Errorf("own = %v", own)
	}
}

// Looks at this computer: what Linux always knows must be there.
func TestSample(t *testing.T) {
	var s Session
	defer s.Close()
	s.Sample()
	time.Sleep(time.Second)
	got := s.Sample()
	if got.CPU.Total == nil || len(got.CPU.Cores) < runtime.NumCPU() || *got.CPU.Total > 100 {
		t.Errorf("cpu = %+v", got.CPU)
	}
	if got.Memory == nil || got.Memory.Used == 0 || got.Memory.Used > got.Memory.Total {
		t.Errorf("memory = %+v", got.Memory)
	}
	if len(got.Disks) == 0 || got.Uptime <= 0 || got.Host == "" {
		t.Errorf("disks = %+v, uptime = %d", got.Disks, got.Uptime)
	}
	// The system of a container is on none of the disks that it sees.
	_, err := os.Stat("/.dockerenv")
	system := slices.IndexFunc(got.Disks, func(d Disk) bool { return slices.Contains(d.Drives, "/") })
	if err != nil && (system < 0 || got.Disks[system].Total == nil) {
		t.Errorf("nothing about the disk of the system: %+v", got.Disks)
	}
	self := uint32(os.Getpid())
	at := slices.IndexFunc(got.Programs, func(p Program) bool {
		return slices.ContainsFunc(p.Processes, func(id ProcessID) bool { return id.ID == self })
	})
	if at < 0 || got.Programs[at].Refused != RefusedOwn || got.Own == nil {
		t.Fatalf("this process is not ours: %d", at)
	}
	if answer := End(got.Programs[at].Processes); answer != Refused {
		t.Errorf("End(ourselves) = %q", answer)
	}
	for _, d := range got.Disks {
		t.Logf("disk %q %v", d.Model, d.Drives)
	}
	for _, n := range got.Networks {
		t.Logf("network %s (%s) %s connected=%v", n.Name, n.Model, n.Type, n.Connected)
	}
	t.Logf("%d programs, gpu %+v", len(got.Programs), got.GPU)
}

// Ends a program that the test started, never another one.
func TestEnd(t *testing.T) {
	cmd := exec.Command("sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	defer func() { _ = cmd.Process.Kill(); <-done }()
	pid := uint32(cmd.Process.Pid)
	var p process
	// Until it is sleep, and no longer the copy of this test.
	for range 100 {
		p, _ = thisMachine().readProcess(pid)
		if p.name == "sleep" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if answer := End([]ProcessID{{pid, "1"}}); answer != Gone {
		t.Errorf("End with another start time = %q", answer)
	}
	id := []ProcessID{{pid, strconv.FormatInt(p.created, 10)}}
	// It is a child of the test, so counted as a program of its own.
	if answer := End(id); answer != Ended {
		t.Fatalf("End = %q", answer)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("still running")
	}
	if answer := End([]ProcessID{{1, "0"}}); answer != Refused {
		t.Errorf("End(init) = %q", answer)
	}
}
