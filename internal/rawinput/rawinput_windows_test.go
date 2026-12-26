package rawinput

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"
	"unsafe"
)

func TestLayouts(t *testing.T) {
	if got := unsafe.Sizeof(device{}); got != 16 {
		t.Errorf("RAWINPUTDEVICE = %d bytes", got)
	}
	if got := unsafe.Sizeof(message{}); got != 48 {
		t.Errorf("MSG = %d bytes", got)
	}
}

func input(kind, size, count uint32, reports ...byte) []byte {
	data := make([]byte, reportsOffset, reportsOffset+len(reports))
	binary.LittleEndian.PutUint32(data, kind)
	binary.LittleEndian.PutUint64(data[8:], 0x1234)
	binary.LittleEndian.PutUint32(data[24:], size)
	binary.LittleEndian.PutUint32(data[28:], count)
	return append(data, reports...)
}

func TestSplit(t *testing.T) {
	source, reports := split(input(typeHID, 2, 2, 1, 2, 3, 4))
	if source != 0x1234 || len(reports) != 2 || !bytes.Equal(reports[0], []byte{1, 2}) || !bytes.Equal(reports[1], []byte{3, 4}) {
		t.Errorf("source %#x, reports %v", source, reports)
	}
	for name, data := range map[string][]byte{
		"empty": nil, "header only": input(typeHID, 2, 1)[:24], "keyboard": input(1, 2, 1, 1, 2),
		"truncated": input(typeHID, 2, 2, 1, 2, 3), "no size": input(typeHID, 0, 5), "huge": input(typeHID, ^uint32(0), ^uint32(0), 1),
	} {
		if _, reports := split(data); len(reports) != 0 {
			t.Errorf("%s: %v", name, reports)
		}
	}
}

func TestIsRemote(t *testing.T) {
	for path, want := range map[string]bool{
		`\\?\HID#{00001812-0000-1000-8000-00805f9b34fb}_Dev_VID&012717_PID&32b2_REV&1027_000000000000#a&1&0&0000#{4d1e55b2}`: true,
		`\\?\HID#VID_046D&PID_C52B&MI_01&Col02#8&1&0&0001#{4d1e55b2}`:                                                        false,
		`\\?\HID#{00001812-0000-1000-8000-00805f9b34fb}_Dev_VID&012717_PID&32b9_REV&1027#{4d1e55b2}`:                         false,
		"": false,
	} {
		if got := isRemote(path); got != want {
			t.Errorf("%q: %v", path, got)
		}
	}
}

// The registration is that of the process: it must be possible to start over.
func TestStartAndStop(t *testing.T) {
	for range 2 {
		l, err := Start(func([]byte) {})
		if err != nil {
			t.Fatal(err)
		}
		select {
		case <-l.Done():
			t.Fatal("ended by itself:", l.Err())
		case <-time.After(50 * time.Millisecond):
		}
		if err := l.Stop(); err != nil || l.Err() != nil {
			t.Fatal(err, l.Err())
		}
	}
}
