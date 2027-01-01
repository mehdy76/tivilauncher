package gibbon

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestSong(t *testing.T) {
	for range 50 {
		song := Song()
		if string(song[:4]) != "RIFF" || string(song[36:40]) != "data" || int(binary.LittleEndian.Uint32(song[40:])) != len(song)-header {
			t.Fatal("not a WAV file")
		}
		if seconds := float64(len(song)-header) / 2 / rate; seconds < 1.5 || seconds > 9 {
			t.Errorf("it lasts %.1f s", seconds)
		}
		top := 0
		for i := header; i < len(song); i += 2 {
			top = max(top, int(int16(binary.LittleEndian.Uint16(song[i:]))))
		}
		if top < 15000 || top > 23000 {
			t.Errorf("its loudest sample is %d", top)
		}
	}
	if bytes.Equal(Song(), Song()) {
		t.Error("twice the same song")
	}
}

func TestCompose(t *testing.T) {
	for _, pick := range []float64{0, 0.4, 0.99} {
		for _, n := range compose(func() float64 { return pick }) {
			for _, pitch := range n.pitches {
				if pitch < 350 || pitch > 2000 {
					t.Errorf("%.0f Hz is not the voice of a gibbon", pitch)
				}
			}
		}
	}
}

func TestWait(t *testing.T) {
	for often, w := range waits {
		for range 200 {
			if got := Wait(often); got < w[0] || got > w[1] {
				t.Errorf("%s: %v", often, got)
			}
		}
	}
	if Wait(Off) != 0 {
		t.Error("it sings when it is off")
	}
}

func TestValid(t *testing.T) {
	for often, want := range map[string]bool{Off: true, Rare: true, Sometimes: true, Often: true, "": false, "x": false} {
		if Valid(often) != want {
			t.Errorf("Valid(%q) is not %v", often, want)
		}
	}
}
