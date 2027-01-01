package volumebar

import (
	"bytes"
	"testing"
)

func TestDraw(t *testing.T) {
	for _, scale := range []float64{2.0 / 3, 1, 2} {
		picture := draw(neutral, 0.5, false, scale)
		at := func(x, y float64) uint8 { return picture.RGBAAt(int(x*scale), int(y*scale)).R }
		if full, empty := at(trackLeft+40, barHeight/2), at(trackRight-40, barHeight/2); full < 250 || empty > 120 {
			t.Errorf("scale %v: half the track is %d, then %d", scale, full, empty)
		}
		if corner := picture.RGBAAt(0, 0); corner.A != 0 {
			t.Errorf("scale %v: the corner is %v", scale, corner)
		}
		for i := 0; i < len(picture.Pix); i += 4 {
			if p := picture.Pix[i : i+4]; max(p[0], p[1], p[2]) > p[3] {
				t.Fatalf("scale %v: %v is brighter than it is opaque", scale, p)
			}
		}
	}
}

func TestStates(t *testing.T) {
	pictures := [][]byte{draw(neutral, 0, false, 1).Pix, draw(neutral, 0.3, false, 1).Pix, draw(neutral, 0.3, true, 1).Pix, draw(neutral, 0.8, false, 1).Pix, draw(neutral, 1, false, 1).Pix}
	for i := range pictures {
		for j := range i {
			if bytes.Equal(pictures[i], pictures[j]) {
				t.Errorf("states %d and %d look the same", j, i)
			}
		}
	}
	for level, want := range map[float32]int{0: 0, 0.296: 30, 1: 100, 1.2: 100, -1: 0} {
		if got := percent(level); got != want {
			t.Errorf("percent(%v) = %d, want %d", level, got, want)
		}
	}
}

func TestLook(t *testing.T) {
	look := Look{Ground: [3]uint8{10, 20, 30}, Ink: [3]uint8{200, 210, 220}, Accent: [3]uint8{250, 0, 120}}
	picture := draw(look, 0.5, false, 1)
	if got := picture.RGBAAt(trackLeft+40, barHeight/2); got.R != 250 || got.G != 0 || got.B != 120 {
		t.Errorf("the track is %v, not of the theme", got)
	}
	if picture.RGBAAt(1, 1).A < 200 {
		t.Error("a theme with square corners has round ones")
	}
	muted := draw(look, 0.5, true, 1).RGBAAt(trackLeft+40, barHeight/2)
	if muted.R > muted.B {
		t.Errorf("without sound the track is %v, as if there were some", muted)
	}
}
