package remotemic

import (
	"bufio"
	"context"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/godbus/dbus/v5"
)

// startBus runs a bus for this test only, in place of the one of the system.
func startBus(t *testing.T) *dbus.Conn {
	t.Helper()
	daemon, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip(err)
	}
	dir, err := os.MkdirTemp("", "bus") // t.TempDir is too long for a socket
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	command := exec.Command(daemon, "--session", "--nofork", "--nopidfile", "--print-address",
		"--address=unix:path="+filepath.Join(dir, "bus"))
	out, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = command.Process.Kill()
		_ = command.Wait()
	})
	address, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DBUS_SYSTEM_BUS_ADDRESS", strings.TrimSpace(address))
	bus, err := dbus.ConnectSystemBus()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bus.Close() })
	return bus
}

// fakeBluez holds what BlueZ would show of made up remotes.
type fakeBluez struct {
	t      *testing.T
	bus    *dbus.Conn
	answer func(b *fakeBluez, command []byte)

	mu      sync.Mutex
	objects objects
	written [][]byte
	kinds   []string
	calls   []string
}

// GetManagedObjects gives a copy: it is encoded after the return, while the test may still add.
func (b *fakeBluez) GetManagedObjects() (objects, *dbus.Error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return maps.Clone(b.objects), nil
}

// add puts one object, whole: what is there is never changed.
func (b *fakeBluez) add(path dbus.ObjectPath, face string, values map[string]dbus.Variant) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.objects[path] = map[string]map[string]dbus.Variant{face: values}
}

// fakeValue is a characteristic.
type fakeValue struct {
	bluez *fakeBluez
	path  dbus.ObjectPath
}

func (v fakeValue) note(call string) {
	v.bluez.mu.Lock()
	defer v.bluez.mu.Unlock()
	v.bluez.calls = append(v.bluez.calls, call+" "+string(v.path[len(v.path)-1:]))
}

func (v fakeValue) StartNotify() *dbus.Error { v.note("start"); return nil }
func (v fakeValue) StopNotify() *dbus.Error  { v.note("stop"); return nil }
func (v fakeValue) WriteValue(data []byte, options map[string]dbus.Variant) *dbus.Error {
	kind, _ := options["type"].Value().(string)
	v.bluez.mu.Lock()
	v.bluez.written = append(v.bluez.written, data)
	v.bluez.kinds = append(v.bluez.kinds, kind)
	v.bluez.mu.Unlock()
	v.bluez.answer(v.bluez, data)
	return nil
}

func (b *fakeBluez) say(path dbus.ObjectPath, data []byte) {
	if err := b.bus.Emit(path, changedMember, valueInterface, map[string]dbus.Variant{"Value": dbus.MakeVariant(data)}, []string{}); err != nil {
		b.t.Error(err)
	}
}

func (b *fakeBluez) device(path dbus.ObjectPath, modalias string, connected bool) {
	b.add(path, deviceInterface, map[string]dbus.Variant{
		"Modalias": dbus.MakeVariant(modalias), "Connected": dbus.MakeVariant(connected)})
}

// service adds a service whose characteristics are named a, b, c...
func (b *fakeBluez) service(device dbus.ObjectPath, name, uuid string, flags []string, values ...string) {
	path := device + "/" + dbus.ObjectPath(name)
	b.add(path, serviceInterface, map[string]dbus.Variant{
		"UUID": dbus.MakeVariant(uuid), "Device": dbus.MakeVariant(device)})
	for i, id := range values {
		value := path + "/" + dbus.ObjectPath(rune('a'+i))
		b.add(value, valueInterface, map[string]dbus.Variant{
			"UUID": dbus.MakeVariant(id), "Service": dbus.MakeVariant(path), "Flags": dbus.MakeVariant(flags)})
		if err := b.bus.Export(fakeValue{b, value}, value, valueInterface); err != nil {
			b.t.Fatal(err)
		}
	}
}

func startBluez(t *testing.T, answer func(*fakeBluez, []byte)) *fakeBluez {
	t.Helper()
	b := &fakeBluez{t: t, bus: startBus(t), objects: objects{}, answer: answer}
	if err := b.bus.Export(b, "/", "org.freedesktop.DBus.ObjectManager"); err != nil {
		t.Fatal(err)
	}
	if reply, err := b.bus.RequestName(bluez, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatal(reply, err)
	}
	return b
}

const (
	xiaomiDevice = "/org/bluez/hci0/dev_AA"
	otherDevice  = "/org/bluez/hci0/dev_00" // before the other one
	voiceAudio   = xiaomiDevice + "/voice/b"
	voiceControl = xiaomiDevice + "/voice/c"
)

func TestRecordThroughBluez(t *testing.T) {
	b := startBluez(t, func(b *fakeBluez, command []byte) {
		switch command[0] {
		case getCaps:
			b.say(voiceControl, caps10())
		case micOpen:
			b.say(voiceControl, []byte{audioStart, 0, codec16k, 9})
			var e encoder
			for f := range slices.Chunk(e.encode(tone(16000, 16000)), frame10) {
				b.say(voiceAudio, f)
			}
			b.say(voiceControl, []byte{audioStop, 2}) // in order: nothing before it is lost
		}
	})
	b.device(otherDevice, "bluetooth:v0001p0001d0001", true)
	b.service(otherDevice, "voice", voiceService, nil, toRemote, fromAudio, fromControl)
	b.device(xiaomiDevice, "bluetooth:v2717p32B8d0100", true)
	b.service(xiaomiDevice, "voice", voiceService, []string{"write-without-response", "notify"}, toRemote, fromAudio, fromControl)

	samples := 0
	if err := (&Source{}).Record(t.Context(), func(s []int16) { samples += len(s) }); err != nil {
		t.Fatal(err)
	}
	if samples != 16000 {
		t.Errorf("%d samples", samples)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if !slices.EqualFunc(b.written, [][]byte{capsRequest, {micOpen, 0}}, slices.Equal) || b.kinds[0] != "command" {
		t.Errorf("wrote % x, %v", b.written, b.kinds)
	}
	if want := []string{"start c", "start b", "stop b", "stop c"}; !slices.Equal(b.calls, want) {
		t.Errorf("%v, want %v", b.calls, want)
	}
}

func TestNoRemoteInBluez(t *testing.T) {
	record := func() error { return (&Source{}).Record(context.Background(), func([]int16) {}) }
	t.Run("no bus", func(t *testing.T) {
		t.Setenv("DBUS_SYSTEM_BUS_ADDRESS", "unix:path="+filepath.Join(t.TempDir(), "none"))
		if err := record(); !errors.Is(err, ErrAbsent) {
			t.Error(err)
		}
		if _, err := Inspect(); err == nil {
			t.Error("services without a bus")
		}
	})
	t.Run("no BlueZ", func(t *testing.T) {
		startBus(t)
		if err := record(); !errors.Is(err, ErrAbsent) {
			t.Error(err)
		}
	})
	t.Run("not connected, or without voice", func(t *testing.T) {
		b := startBluez(t, nil)
		b.device(otherDevice, "", false)
		b.service(otherDevice, "voice", voiceService, nil, toRemote, fromAudio, fromControl)
		b.device(xiaomiDevice, "bluetooth:v2717p32B2d0403", true)
		if err := record(); !errors.Is(err, ErrAbsent) {
			t.Error(err)
		}
	})
	t.Run("not whole", func(t *testing.T) {
		b := startBluez(t, nil)
		b.device(xiaomiDevice, "", true)
		b.service(xiaomiDevice, "voice", voiceService, nil, toRemote, fromAudio)
		if err := record(); err == nil || errors.Is(err, ErrAbsent) {
			t.Error(err)
		}
	})
}

func TestInspectBluez(t *testing.T) {
	b := startBluez(t, nil)
	b.device(xiaomiDevice, "bluetooth:v2717p32B2d0403", false)
	b.service(xiaomiDevice, "battery", "0000180f-0000-1000-8000-00805f9b34fb", []string{"read", "write-without-response"}, "00002a19-0000-1000-8000-00805f9b34fb")
	b.device(otherDevice, "bluetooth:v0001p0001d0001", true)
	b.service(otherDevice, "battery", "0000180f-0000-1000-8000-00805f9b34fb", nil)
	b.service(otherDevice, "voice", voiceService, nil, toRemote)
	got, err := Inspect()
	if err != nil || len(got) != 2 {
		t.Fatalf("%+v, %v", got, err)
	}
	if !got[0].Voice || got[0].Characteristics[0].UUID != toRemote {
		t.Errorf("%+v", got[0])
	}
	if got[1].Voice || got[1].Characteristics[0] != (Characteristic{"2a19", "read, write without response"}) {
		t.Errorf("%+v", got[1])
	}
}
