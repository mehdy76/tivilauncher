package keyboard

import (
	"testing"
	"unsafe"
)

// Nothing here is injected: the mouse is the one of whoever runs the tests.
func TestMouseInputs(t *testing.T) {
	if size := unsafe.Sizeof(mouseInput{}); size != inputStructureSize {
		t.Errorf("INPUT of %d bytes", size)
	}
	got := mouseInputs(MouseEvent{X: -5, Y: 7, Wheel: -120}, false)
	if len(got) != 2 || got[0].Flags != mouseMove || got[0].X != -5 || got[0].Y != 7 || got[1].Flags != mouseWheel || int32(got[1].Data) != -120 {
		t.Errorf("%+v", got)
	}
	for _, test := range []struct {
		event   MouseEvent
		swapped bool
		flags   uint32
	}{
		{MouseEvent{Left: true, Down: true}, false, mouseLeftDown},
		{MouseEvent{Right: true}, false, mouseRightUp},
		{MouseEvent{Left: true, Down: true}, true, mouseRightDown},
		{MouseEvent{Right: true}, true, mouseLeftUp},
	} {
		if got := mouseInputs(test.event, test.swapped); len(got) != 1 || got[0].Flags != test.flags {
			t.Errorf("%+v, swapped %v: %+v", test.event, test.swapped, got)
		}
	}
	if got := mouseInputs(MouseEvent{}, false); len(got) != 0 {
		t.Errorf("nothing gives %+v", got)
	}
}
