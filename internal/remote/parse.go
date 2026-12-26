package remote

import (
	"bytes"
	"encoding/binary"
)

// L2CAP length 11, ATT channel 0x0004, opcode 0x1B (handle value notification).
var framePrefix = []byte{0x0B, 0x00, 0x04, 0x00, 0x1B}

const (
	handleOffset = 5
	valueOffset  = 7
	keyOffset    = valueOffset + 2
	frameLength  = valueOffset + 8
)

// ParseNotification finds the first valid remote report anywhere in an event
// payload. The payload may belong to another device, such as a keyboard, so its
// content must never be logged. It does not allocate.
func ParseNotification(payload []byte) (Report, bool) {
	for start := 0; ; start++ {
		i := bytes.Index(payload[start:], framePrefix)
		if i < 0 {
			return Report{}, false
		}
		start += i
		if len(payload)-start < frameLength {
			return Report{}, false
		}
		frame := payload[start : start+frameLength]
		if button, ok := decodeValue(frame[valueOffset:]); ok {
			return Report{Handle: binary.LittleEndian.Uint16(frame[handleOffset:]), Button: button}, true
		}
	}
}

// ParseReport reads a report as Windows gives it to programs, when the filter
// driver serves the remote: the identifier, then what a notification carries.
func ParseReport(report []byte) (Button, bool) {
	const identifier = 1
	if len(report) != 1+frameLength-valueOffset || report[0] != identifier {
		return ButtonNone, false
	}
	return decodeValue(report[1:])
}

// decodeValue accepts only the key byte being set: modifiers or a second key
// mean the report does not come from the remote.
func decodeValue(value []byte) (Button, bool) {
	const key = keyOffset - valueOffset
	for i, c := range value {
		if i != key && c != 0 {
			return ButtonNone, false
		}
	}
	switch value[key] {
	case 0x00:
		return ButtonNone, true
	case 0x28:
		return ButtonOK, true
	case 0x3E:
		return ButtonMic, true
	case 0x4A:
		return ButtonHome, true
	case 0x4F:
		return ButtonRight, true
	case 0x50:
		return ButtonLeft, true
	case 0x51:
		return ButtonDown, true
	case 0x52:
		return ButtonUp, true
	case 0x66:
		return ButtonPower, true
	case 0x80:
		return ButtonVolumeUp, true
	case 0x81:
		return ButtonVolumeDown, true
	case 0xF1:
		return ButtonBack, true
	}
	return ButtonNone, false
}
