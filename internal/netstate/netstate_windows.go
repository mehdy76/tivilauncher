// Package netstate tells whether the computer is online.
package netstate

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var procHint = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetNetworkConnectivityHint")

// connectivityHint is NL_NETWORK_CONNECTIVITY_HINT.
type connectivityHint struct {
	level int32
	cost  int32
	flags [3]uint8
	_     uint8
}

const (
	levelUnknown     = 0
	levelInternet    = 3
	levelConstrained = 4
)

// Online reports what Windows knows, without sending anything. It says yes when
// Windows does not know, since a wrong alert is worse than none.
func Online() bool {
	var hint connectivityHint
	if r, _, _ := procHint.Call(uintptr(unsafe.Pointer(&hint))); r != 0 {
		return true
	}
	return online(hint.level)
}

func online(level int32) bool {
	switch level {
	case levelUnknown, levelInternet, levelConstrained:
		return true
	}
	return false
}
