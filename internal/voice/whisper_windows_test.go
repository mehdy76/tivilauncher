package voice

import (
	"testing"
	"unsafe"
)

// Sizes and offsets printed by a C program with the mingw-w64 headers, amd64.
func TestLayouts(t *testing.T) {
	var h waveHeader
	var f waveFormat
	for name, v := range map[string][2]uintptr{
		"WAVEHDR":                 {unsafe.Sizeof(h), 48},
		"WAVEHDR.dwBytesRecorded": {unsafe.Offsetof(h.recorded), 12},
		"WAVEHDR.dwFlags":         {unsafe.Offsetof(h.flags), 24},
		"WAVEHDR.lpNext":          {unsafe.Offsetof(h.next), 32},
		"WAVEFORMATEX.cbSize":     {unsafe.Offsetof(f.extra), 16},
	} {
		if v[0] != v[1] {
			t.Errorf("%s: %d, want %d", name, v[0], v[1])
		}
	}
}
