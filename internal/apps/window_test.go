package apps

import "testing"

func TestInPlace(t *testing.T) {
	tv := rectangle{Right: 3840, Bottom: 2160}
	left := rectangle{Left: -1920, Top: -100, Right: 0, Bottom: 980}
	for _, test := range []struct {
		screen rectangle
		place  Place
		want   rectangle
	}{
		{tv, Full, tv},
		{tv, TopLeft, rectangle{Left: 192, Top: 108, Right: 1472, Bottom: 828}},
		{tv, TopRight, rectangle{Left: 2368, Top: 108, Right: 3648, Bottom: 828}},
		{tv, BottomLeft, rectangle{Left: 192, Top: 1332, Right: 1472, Bottom: 2052}},
		{tv, BottomRight, rectangle{Left: 2368, Top: 1332, Right: 3648, Bottom: 2052}},
		{left, Full, left},
		{left, TopLeft, rectangle{Left: -1824, Top: -46, Right: -1184, Bottom: 314}},
		{left, BottomRight, rectangle{Left: -736, Top: 566, Right: -96, Bottom: 926}},
	} {
		if got, err := inPlace(test.screen, test.place); err != nil || got != test.want {
			t.Errorf("%s of %v: %v, %v", test.place, test.screen, got, err)
		}
	}
	if _, err := inPlace(tv, "middle"); err == nil {
		t.Error("accepted an unknown place")
	}
}

func TestFit(t *testing.T) {
	half := Preview{X: 0.25, Y: 0.25, Width: 0.5, Height: 0.5}
	for _, test := range []struct {
		width, height int32
		want          rectangle
	}{
		{3840, 2160, rectangle{Left: 480, Top: 270, Right: 1440, Bottom: 810}},
		{1000, 1000, rectangle{Left: 690, Top: 270, Right: 1230, Bottom: 810}},
		{960, 270, rectangle{Left: 480, Top: 405, Right: 1440, Bottom: 675}},
		{0, 0, rectangle{Left: 480, Top: 270, Right: 1440, Bottom: 810}},
	} {
		if got := fit(half, 1920, 1080, test.width, test.height); got != test.want {
			t.Errorf("%dx%d: %v", test.width, test.height, got)
		}
	}
}

func TestPart(t *testing.T) {
	// A second monitor, left of and above the first one.
	screen := rectangle{Left: -1000, Top: -100, Right: 0, Bottom: 900}
	third := 1.0 / 3
	for _, test := range []struct {
		x, y, width, height float64
		want                rectangle
	}{
		{0, 0, 1, 1, screen},
		{0, 0, third, third, rectangle{Left: -1000, Top: -100, Right: -667, Bottom: 233}},
		{third, third, third, third, rectangle{Left: -667, Top: 233, Right: -333, Bottom: 567}},
		{2 * third, 2 * third, third, third, rectangle{Left: -333, Top: 567, Right: 0, Bottom: 900}},
	} {
		if got := part(screen, test.x, test.y, test.width, test.height); got != test.want {
			t.Errorf("%+v: %v", test, got)
		}
	}
}
