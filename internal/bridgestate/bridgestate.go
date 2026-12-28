// Package bridgestate names the locks that tell other processes whether the bridge
// runs. They carry no data: keys are the only messages.
package bridgestate

import "errors"

// Instance exists as long as a bridge is started, Ready as long as it is
// actually connected to the driver or the trace, and to the keyboard.
const (
	Instance = `Local\TiviLauncherBridge`
	Ready    = `Local\TiviLauncherBridgeReady`
)

// TraceSession is the Bluetooth trace that the bridge reads.
const TraceSession = "TiviLauncherBridge"

// ErrHeld means another process holds the name.
var ErrHeld = errors.New("name already held")
