package netstate

import (
	"testing"
	"unsafe"
)

func TestOnline(t *testing.T) {
	if size := unsafe.Sizeof(connectivityHint{}); size != 12 {
		t.Errorf("NL_NETWORK_CONNECTIVITY_HINT size = %d", size)
	}
	for level, want := range map[int32]bool{0: true, 1: false, 2: false, 3: true, 4: true} {
		if online(level) != want {
			t.Errorf("level %d", level)
		}
	}
	t.Logf("this computer: %v", Online())
}
