package apps

import (
	"testing"
	"unsafe"
)

func TestAlpha(t *testing.T) {
	for transparency, want := range map[int]uintptr{-5: 255, 0: 255, 40: 153, 100: 0, 120: 0} {
		if got := alpha(transparency); got != want {
			t.Errorf("%d%%: %d", transparency, got)
		}
	}
}

func TestThumbnailPropertiesArePacked(t *testing.T) {
	var p thumbnailProperties
	if o, v, c := unsafe.Offsetof(p.opacity), unsafe.Offsetof(p.visible), unsafe.Offsetof(p.clientAreaOnly); o != 36 || v != 37 || c != 41 {
		t.Errorf("offsets %d, %d, %d", o, v, c)
	}
}
