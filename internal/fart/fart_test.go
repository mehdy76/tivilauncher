package fart

import (
	"encoding/binary"
	"testing"
)

func TestSounds(t *testing.T) {
	sounds := load()
	if len(sounds) < 10 {
		t.Fatalf("only %d sounds", len(sounds))
	}
	for i, s := range sounds {
		if string(s[:4]) != "RIFF" || string(s[36:40]) != "data" || int(binary.LittleEndian.Uint32(s[40:])) != len(s)-header {
			t.Errorf("sound %d: not the header that scaled expects", i)
		}
		if bits := binary.LittleEndian.Uint16(s[34:]); bits != 16 {
			t.Errorf("sound %d: %d bits", i, bits)
		}
	}
}

func TestAnother(t *testing.T) {
	seen := make(map[int]bool)
	last := 0
	for range 1000 {
		next := another(last, 5)
		if next == last || next < 0 || next >= 5 {
			t.Fatalf("%d after %d", next, last)
		}
		last = next
		seen[next] = true
	}
	if len(seen) != 5 {
		t.Errorf("only %d of the 5 sounds came", len(seen))
	}
}

func TestScaled(t *testing.T) {
	sound := make([]byte, header+4)
	loud, low := int16(1000), int16(-1000)
	binary.LittleEndian.PutUint16(sound[header:], uint16(loud))
	binary.LittleEndian.PutUint16(sound[header+2:], uint16(low))
	half := scaled(sound, 0.5)
	if a, b := int16(binary.LittleEndian.Uint16(half[header:])), int16(binary.LittleEndian.Uint16(half[header+2:])); a != 500 || b != -500 {
		t.Errorf("got %d and %d", a, b)
	}
	if int16(binary.LittleEndian.Uint16(sound[header:])) != loud {
		t.Error("the sound itself changed")
	}
}

func TestValid(t *testing.T) {
	for volume, want := range map[string]bool{Off: true, Quiet: true, Normal: true, Loud: true, "": false, "x": false} {
		if Valid(volume) != want {
			t.Errorf("Valid(%q) is not %v", volume, want)
		}
	}
}
