package remotemic

import (
	"context"
	"errors"
	"os"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Sizes and offsets printed by a C program with the mingw-w64 headers, amd64.
func TestLayouts(t *testing.T) {
	var c characteristic
	var d descriptor
	var v configuration
	var e changedEvent
	for name, got := range map[string][2]uintptr{
		"BTH_LE_UUID":                             {unsafe.Sizeof(uuid{}), 20},
		"BTH_LE_UUID.Value":                       {unsafe.Offsetof(c.id.value), 4},
		"BTH_LE_GATT_SERVICE":                     {unsafe.Sizeof(service{}), 24},
		"BTH_LE_GATT_SERVICE.AttributeHandle":     {unsafe.Offsetof(service{}.handle), 20},
		"BTH_LE_GATT_CHARACTERISTIC":              {unsafe.Sizeof(c), 36},
		"CharacteristicUuid":                      {unsafe.Offsetof(c.id), 4},
		"AttributeHandle":                         {unsafe.Offsetof(c.handle), 24},
		"CharacteristicValueHandle":               {unsafe.Offsetof(c.valueHandle), 26},
		"IsNotifiable":                            {unsafe.Offsetof(c.notify), 33},
		"HasExtendedProperties":                   {unsafe.Offsetof(c.extended), 35},
		"BTH_LE_GATT_DESCRIPTOR":                  {unsafe.Sizeof(d), 32},
		"DescriptorType":                          {unsafe.Offsetof(d.kind), 4},
		"DescriptorUuid":                          {unsafe.Offsetof(d.id), 8},
		"BTH_LE_GATT_DESCRIPTOR.AttributeHandle":  {unsafe.Offsetof(d.handle), 28},
		"BTH_LE_GATT_DESCRIPTOR_VALUE":            {unsafe.Sizeof(v), 80},
		"IsSubscribeToNotification":               {unsafe.Offsetof(v.notify), 24},
		"DataSize":                                {unsafe.Offsetof(v.size), 72},
		"Data":                                    {unsafe.Offsetof(v.data), 76},
		"BTH_LE_GATT_CHARACTERISTIC_VALUE.Data":   {unsafe.Offsetof(value{}.data), 4},
		"VALUE_CHANGED_EVENT_REGISTRATION":        {unsafe.Offsetof(registration{}.characteristics), 4},
		"BLUETOOTH_GATT_VALUE_CHANGED_EVENT":      {unsafe.Sizeof(e), 24},
		"VALUE_CHANGED_EVENT.CharacteristicValue": {unsafe.Offsetof(e.value), 16},
		"CharacteristicValueDataSize, the size_t": {unsafe.Offsetof(e.size), 8},
	} {
		if got[0] != got[1] {
			t.Errorf("%s: %d, want %d", name, got[0], got[1])
		}
	}
}

func TestPaths(t *testing.T) {
	const path = `\\?\BTHLEDevice#{AB5E0001-5A21-4F05-BC7D-AF01F617B664}_Dev_VID&012717_PID&32b2_REV&0100_001122334455#9&1&0&0012#{6e3bb679-4372-40c8-9eaa-4509df260cd8}`
	if !isXiaomi(path) || pathUUID(path) != voiceService {
		t.Errorf("%v, %q", isXiaomi(path), pathUUID(path))
	}
	if isXiaomi(`\\?\bthledevice#{0000180f-0000-1000-8000-00805f9b34fb}_dev_vid&02046d_pid&2717_rev&0013`) || isXiaomi("vid&27") {
		t.Error("another device taken for a Xiaomi")
	}
}

func TestUUID(t *testing.T) {
	long, err := windows.GUIDFromString("{AB5E0001-5A21-4F05-BC7D-AF01F617B664}")
	if err != nil {
		t.Fatal(err)
	}
	if got := (uuid{value: long}).String(); got != voiceService {
		t.Error(got)
	}
	if got := (uuid{short: 1, value: windows.GUID{Data1: 0xFFFF180F}}).String(); got != "180f" {
		t.Error(got)
	}
}

// The callback as Windows calls it, with made up events.
func TestChanged(t *testing.T) {
	l := &gattLink{queue: make(chan packet, 1)}
	l.audio.handle, l.audio.valueHandle, l.control.handle = 10, 11, 20
	const id = 1 << 40
	linksMu.Lock()
	links[id] = l
	linksMu.Unlock()
	defer func() {
		linksMu.Lock()
		delete(links, id)
		linksMu.Unlock()
	}()
	v := &value{size: 2, data: [8]byte{1, 2, 3}}
	changed(0, &changedEvent{handle: 99, value: v}, id)
	changed(0, &changedEvent{handle: 11, value: v}, id+1)
	changed(0, &changedEvent{handle: 11}, id)
	changed(0, &changedEvent{handle: 11, value: v}, id)
	changed(0, &changedEvent{handle: 20, value: v}, id) // the queue is full: dropped
	if p := <-l.queue; !p.audio || string(p.data) != "\x01\x02" || len(l.queue) != 0 {
		t.Errorf("%+v", p)
	}
}

// TestLive reads the services of every Bluetooth LE device of this PC, which
// checks the calls to Windows without the remote. It only reads.
//
//	$env:REMOTEMIC_LIVE = "1"; go test -v -run Live ./internal/remotemic
func TestLive(t *testing.T) {
	if os.Getenv("REMOTEMIC_LIVE") == "" {
		t.Skip("set REMOTEMIC_LIVE to run it")
	}
	all, err := inspect(func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range all {
		t.Logf("%s voice=%v err=%v %+v", s.UUID, s.Voice, s.Err, s.Characteristics)
	}
	_, err = openLink(context.Background())
	t.Logf("link: %v, absent %v", err, errors.Is(err, ErrAbsent))
}
