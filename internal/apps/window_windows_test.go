package apps

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestInPlace(t *testing.T) {
	tv := windows.Rect{Right: 3840, Bottom: 2160}
	left := windows.Rect{Left: -1920, Top: -100, Right: 0, Bottom: 980}
	for _, test := range []struct {
		screen windows.Rect
		place  Place
		want   windows.Rect
	}{
		{tv, Full, tv},
		{tv, TopLeft, windows.Rect{Left: 192, Top: 108, Right: 1472, Bottom: 828}},
		{tv, TopRight, windows.Rect{Left: 2368, Top: 108, Right: 3648, Bottom: 828}},
		{tv, BottomLeft, windows.Rect{Left: 192, Top: 1332, Right: 1472, Bottom: 2052}},
		{tv, BottomRight, windows.Rect{Left: 2368, Top: 1332, Right: 3648, Bottom: 2052}},
		{left, Full, left},
		{left, TopLeft, windows.Rect{Left: -1824, Top: -46, Right: -1184, Bottom: 314}},
		{left, BottomRight, windows.Rect{Left: -736, Top: 566, Right: -96, Bottom: 926}},
	} {
		if got, err := inPlace(test.screen, test.place); err != nil || got != test.want {
			t.Errorf("%s of %v: %v, %v", test.place, test.screen, got, err)
		}
	}
	if _, err := inPlace(tv, "middle"); err == nil {
		t.Error("accepted an unknown place")
	}
}

func TestAlpha(t *testing.T) {
	for transparency, want := range map[int]uintptr{-5: 255, 0: 255, 40: 153, 100: 0, 120: 0} {
		if got := alpha(transparency); got != want {
			t.Errorf("%d%%: %d", transparency, got)
		}
	}
}

func TestFit(t *testing.T) {
	half := Preview{X: 0.25, Y: 0.25, Width: 0.5, Height: 0.5}
	for _, test := range []struct {
		width, height int32
		want          windows.Rect
	}{
		{3840, 2160, windows.Rect{Left: 480, Top: 270, Right: 1440, Bottom: 810}},
		{1000, 1000, windows.Rect{Left: 690, Top: 270, Right: 1230, Bottom: 810}},
		{960, 270, windows.Rect{Left: 480, Top: 405, Right: 1440, Bottom: 675}},
		{0, 0, windows.Rect{Left: 480, Top: 270, Right: 1440, Bottom: 810}},
	} {
		if got := fit(half, 1920, 1080, test.width, test.height); got != test.want {
			t.Errorf("%dx%d: %v", test.width, test.height, got)
		}
	}
}

func TestThumbnailPropertiesArePacked(t *testing.T) {
	var p thumbnailProperties
	if o, v, c := unsafe.Offsetof(p.opacity), unsafe.Offsetof(p.visible), unsafe.Offsetof(p.clientAreaOnly); o != 36 || v != 37 || c != 41 {
		t.Errorf("offsets %d, %d, %d", o, v, c)
	}
}

func TestPart(t *testing.T) {
	// A second monitor, left of and above the first one.
	screen := windows.Rect{Left: -1000, Top: -100, Right: 0, Bottom: 900}
	third := 1.0 / 3
	for _, test := range []struct {
		x, y, width, height float64
		want                windows.Rect
	}{
		{0, 0, 1, 1, screen},
		{0, 0, third, third, windows.Rect{Left: -1000, Top: -100, Right: -667, Bottom: 233}},
		{third, third, third, third, windows.Rect{Left: -667, Top: 233, Right: -333, Bottom: 567}},
		{2 * third, 2 * third, third, third, windows.Rect{Left: -333, Top: 567, Right: 0, Bottom: 900}},
	} {
		if got := part(screen, test.x, test.y, test.width, test.height); got != test.want {
			t.Errorf("%+v: %v", test, got)
		}
	}
}
