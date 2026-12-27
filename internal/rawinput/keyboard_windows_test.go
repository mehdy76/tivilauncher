package rawinput

import (
	"encoding/binary"
	"testing"
	"time"

	"tivilauncher/internal/keyboard"
	"tivilauncher/internal/remote"
)

func keyInput(source uint64, key, flags uint16, extra uint32) []byte {
	data := make([]byte, keyboardSize)
	binary.LittleEndian.PutUint32(data, typeKeyboard)
	binary.LittleEndian.PutUint64(data[8:], source)
	binary.LittleEndian.PutUint16(data[headerSize+2:], flags)
	binary.LittleEndian.PutUint16(data[headerSize+6:], key)
	binary.LittleEndian.PutUint32(data[headerSize+12:], extra)
	return data
}

func TestOriginOf(t *testing.T) {
	for name, c := range map[string]struct {
		data []byte
		want Origin
	}{
		"a keyboard":       {keyInput(7, 0x28, 2, 0), Typed},
		"the bridge":       {keyInput(0, 0x28, 2, 0), Injected},
		"given back by it": {keyInput(0, 0x27, 2, keyboard.Replayed), Typed},
		"released":         {keyInput(7, 0x28, 3, 0), Unknown},
		"Shift":            {keyInput(7, 0x10, 0, 0), Unknown},
		"volume":           {keyInput(0, 0xAF, 0, 0), Unknown},
		"not a keyboard":   {input(typeHID, 2, 2, 1, 2, 3, 4), Unknown},
		"empty":            {nil, Unknown},
	} {
		if _, got := originOf(c.data); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// Neither Windows nor TiviLauncher uses F22.
func TestWatchOrigins(t *testing.T) {
	got := make(chan Origin, 16)
	l, err := WatchOrigins(func(o Origin) { got <- o })
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Stop() }()
	for _, c := range []struct {
		send func(remote.Key, bool) error
		want Origin
	}{{keyboard.Send, Injected}, {keyboard.Replay, Typed}} {
		if err := c.send(remote.KeyF22, true); err != nil {
			t.Skip("Windows refuses keys:", err)
		}
		_ = c.send(remote.KeyF22, false)
		for found := false; !found; {
			select {
			case o := <-got: // other tests may send keys too
				found = o == c.want
			case <-time.After(2 * time.Second):
				t.Fatalf("no key of origin %v", c.want)
			}
		}
	}
}
