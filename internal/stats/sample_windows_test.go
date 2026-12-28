package stats

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// Looks at this PC: what Windows always knows must be there.
func TestSample(t *testing.T) {
	var s Session
	defer s.Close()
	s.Sample()
	time.Sleep(time.Second)
	got := s.Sample()
	if got.CPU.Total == nil || len(got.CPU.Cores) != runtime.NumCPU() || *got.CPU.Total > 100 {
		t.Errorf("cpu = %+v", got.CPU)
	}
	if got.Memory == nil || got.Memory.Used == 0 || got.Memory.Used > got.Memory.Total {
		t.Errorf("memory = %+v", got.Memory)
	}
	// The disk of Windows comes first.
	if len(got.Disks) == 0 || got.Disks[0].Total == nil || got.Disks[0].Size == nil || got.Disks[0].Read == nil || got.Uptime <= 0 || got.Host == "" {
		t.Errorf("disks = %+v, uptime = %d", got.Disks, got.Uptime)
	}
	if _, ok := route(); ok && (len(got.Networks) == 0 || !got.Networks[0].Connected || got.Networks[0].Down == nil) {
		t.Errorf("networks = %+v", got.Networks)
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
	for _, p := range got.Programs {
		if p.ID == "explorer.exe" && p.Refused == "" {
			t.Error("Explorer could be ended")
		}
	}
	show := func(v *float64) string {
		if v == nil {
			return "-"
		}
		return strconv.FormatFloat(*v, 'f', 1, 64)
	}
	t.Logf("cpu %s%% at %s MHz, %d programs", show(got.CPU.Total), show(got.CPU.MHz), len(got.Programs))
	if g := got.GPU; g != nil {
		t.Logf("gpu %q %s%%", g.Name, show(g.Load))
	}
	size := func(v *uint64) uint64 {
		if v == nil {
			return 0
		}
		return *v
	}
	for _, n := range got.Networks {
		t.Logf("network %q (%s) %s connected=%v link %d down %s up %s", n.Name, n.Model, n.Type, n.Connected, size(n.Link), show(n.Down), show(n.Up))
	}
	for _, d := range got.Disks {
		t.Logf("disk %q %v size %d free %d of %d read %s write %s active %s", d.Model, d.Drives, size(d.Size), size(d.Free), size(d.Total), show(d.Read), show(d.Write), show(d.Active))
	}
}

// Ends a program that the test started, never another one.
func TestEnd(t *testing.T) {
	// A copy outside the Windows folder: nothing under it may be ended.
	ping, err := exec.LookPath("ping.exe")
	if err != nil {
		t.Skip("no ping")
	}
	data, err := os.ReadFile(ping)
	if err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(t.TempDir(), "stats-victim.exe")
	if err := os.WriteFile(copied, data, 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(copied, "-n", "60", "127.0.0.1")
	if err := cmd.Start(); err != nil {
		t.Skipf("cannot start the copy: %v", err)
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	defer func() { _ = cmd.Process.Kill(); <-done }()

	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(cmd.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	start, err := created(handle)
	_ = windows.CloseHandle(handle)
	if err != nil {
		t.Fatal(err)
	}
	if answer := End([]ProcessID{{uint32(cmd.Process.Pid), "1"}}); answer != Gone {
		t.Errorf("End with another start time = %q", answer)
	}
	id := []ProcessID{{uint32(cmd.Process.Pid), start}}
	if windows.GetCurrentProcessToken().IsElevated() {
		if answer := End(id); answer != Refused {
			t.Errorf("End(elevated) = %q", answer)
		}
		return
	}
	if answer := End(id); answer != Ended {
		t.Fatalf("End = %q", answer)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("still running")
	}
	if answer := End([]ProcessID{{4, "0"}}); answer != Refused {
		t.Errorf("End(System) = %q", answer)
	}
}

func TestDescribeDisk(t *testing.T) {
	d := make([]byte, 64)
	binary.LittleEndian.PutUint32(d[16:], 40) // product, without vendor
	binary.LittleEndian.PutUint32(d[28:], busFileBackedVirtual)
	copy(d[40:], "Virtual Disk  \x00")
	if model, virtual := describeDisk(d); model != "Virtual Disk" || !virtual {
		t.Errorf("got %q %v", model, virtual)
	}
	binary.LittleEndian.PutUint32(d[12:], 1000) // outside: ignored
	if model, _ := describeDisk(d); model != "Virtual Disk" {
		t.Errorf("got %q", model)
	}
}
