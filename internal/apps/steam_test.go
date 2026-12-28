package apps

import "testing"

func TestBigPicture(t *testing.T) {
	for _, c := range []struct {
		title       string
		fills, want bool
	}{
		{"Steam Big Picture Mode", true, true},
		{"Steam Big Picture Mode", false, true}, // in a corner
		{"Mode Big\u00a0Picture de Steam", false, true},
		{"Steam Big-Picture-Modus", false, true},
		{"Steam 大屏幕模式", true, true},
		{"Steam", false, false},
		{"Steam", true, false}, // maximised, without a taskbar
		{"Connexion à Steam", false, false},
	} {
		if got := isBigPicture(c.title, c.fills); got != c.want {
			t.Errorf("%q, fills %v: %v", c.title, c.fills, got)
		}
	}
}
