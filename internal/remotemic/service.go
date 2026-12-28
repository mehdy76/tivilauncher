package remotemic

import (
	"errors"
	"time"
)

// The service of ATVV, and its three values.
const (
	voiceService = "ab5e0001-5a21-4f05-bc7d-af01f617b664"
	toRemote     = "ab5e0002-5a21-4f05-bc7d-af01f617b664"
	fromAudio    = "ab5e0003-5a21-4f05-bc7d-af01f617b664"
	fromControl  = "ab5e0004-5a21-4f05-bc7d-af01f617b664"

	openTime = 2 * time.Second // the systems wait far longer for a device asleep
)

var errTooLong = errors.New("the remote does not connect in time")

// Service is a GATT service of a remote, as the system remembers it.
type Service struct {
	UUID            string
	Voice           bool  // the one of the microphone
	Err             error // the system keeps the service to itself
	Characteristics []Characteristic
}

// Characteristic is one value of a service.
type Characteristic struct {
	UUID       string
	Properties string // such as "read, notify"
}
