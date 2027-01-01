package scream

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestShriek(t *testing.T) {
	for range 20 {
		sound := Shriek()
		if string(sound[:4]) != "RIFF" || string(sound[36:40]) != "data" || int(binary.LittleEndian.Uint32(sound[40:])) != len(sound)-header {
			t.Fatal("not a WAV file")
		}
		if seconds := float64(len(sound)-header) / 2 / rate; math.Abs(seconds-lasts.Seconds()) > 0.01 {
			t.Errorf("it lasts %.2f s, the picture %v", seconds, lasts)
		}
		top, early, power := 0.0, 0.0, 0.0
		for i := header; i < len(sound); i += 2 {
			sample := math.Abs(float64(int16(binary.LittleEndian.Uint16(sound[i:]))))
			top = max(top, sample)
			power += sample * sample
			if i < header+2*rate/50 {
				early = top
			}
		}
		if early < 0.6*top {
			t.Errorf("it does not start at once: %.0f, then %.0f", early, top)
		}
		// Always at the ceiling, it would be a buzz rather than a voice.
		if strength := math.Sqrt(power/float64(len(sound)-header)*2) / math.MaxInt16; strength < 0.25 || strength > 0.65 {
			t.Errorf("its strength is %.2f", strength)
		}
		if top < 0.8*math.MaxInt16 || top > peak*math.MaxInt16 {
			t.Errorf("its loudest sample is %.0f", top)
		}
	}
	if bytes.Equal(Shriek(), Shriek()) {
		t.Error("twice the same shriek")
	}
}

// Flashes are dangerous to some people: once the face is there, the light must not change.
func TestNoFlash(t *testing.T) {
	out := image.NewRGBA(image.Rect(0, 0, 320, 180))
	for range 5 {
		g := pull(rand.Float64)
		low, high := 255.0, 0.0
		for at := jumps; at < lasts; at += 33 * time.Millisecond {
			g.draw(out, at)
			sum := 0.0
			for i := 0; i < len(out.Pix); i += 4 {
				sum += 0.21*float64(out.Pix[i]) + 0.72*float64(out.Pix[i+1]) + 0.07*float64(out.Pix[i+2])
			}
			light := sum / 320 / 180
			low, high = min(low, light), max(high, light)
		}
		if high-low > 20 {
			t.Errorf("the light goes from %.0f to %.0f", low, high)
		}
	}
}

// With SCREAM_PICTURES, a folder, it leaves pictures to look at.
func TestDraw(t *testing.T) {
	folder := os.Getenv("SCREAM_PICTURES")
	out := image.NewRGBA(image.Rect(0, 0, 960, 540))
	for i, at := range []time.Duration{0, 90 * time.Millisecond, 400 * time.Millisecond, 900 * time.Millisecond, 1500 * time.Millisecond} {
		before := bytes.Clone(out.Pix)
		pull(rand.Float64).draw(out, at)
		if bytes.Equal(before, out.Pix) {
			t.Errorf("nothing moved at %v", at)
		}
		if folder == "" {
			continue
		}
		var file bytes.Buffer
		if err := png.Encode(&file, out); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, string(rune('a'+i))+".png"), file.Bytes(), 0o600); err != nil {
			t.Fatal(err)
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
		t.Error("it comes when it is off")
	}
}

func TestValid(t *testing.T) {
	for often, want := range map[string]bool{Off: true, Rare: true, Often: true, "": false, "x": false} {
		if Valid(often) != want {
			t.Errorf("Valid(%q) is not %v", often, want)
		}
	}
}

func BenchmarkDraw(b *testing.B) {
	out := image.NewRGBA(image.Rect(0, 0, 960, 540))
	g := pull(rand.Float64)
	face()
	for b.Loop() {
		g.draw(out, time.Second)
	}
}
