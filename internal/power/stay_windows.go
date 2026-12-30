package power

import "golang.org/x/sys/windows"

var procSetExecutionState = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadExecutionState")

const (
	stateSystem  = 0x1 // ES_SYSTEM_REQUIRED
	stateDisplay = 0x2 // ES_DISPLAY_REQUIRED
)

// StayOn makes Windows count from now the time before it turns the screen off or sleeps,
// as if the user had touched something. Call it again for as long as it matters.
func StayOn() { _, _, _ = procSetExecutionState.Call(stateSystem | stateDisplay) }
