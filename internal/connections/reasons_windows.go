package connections

// WLAN_REASON_CODE, from wlanapi.h.
const (
	reasonNotVisible     = 0x28002
	reasonNotAvailable   = 0x2800b
	reasonSecurityFailed = 0x38006
	reasonSecurityLate   = 0x38007
	reasonNoVisibleAP    = 0x38014
	reasonAuthLate       = 0x48003
	reasonKeyStartLate   = 0x48004
	reasonKeyLate        = 0x48005
	reasonKeyFormat      = 0x48012
	reasonKeyMismatch    = 0x48014
)

// problemOf words the reason why Windows did not connect.
func problemOf(reason uint32) Problem {
	switch reason {
	case reasonKeyMismatch, reasonKeyFormat, reasonKeyLate, reasonKeyStartLate, reasonAuthLate, reasonSecurityFailed, reasonSecurityLate:
		return WrongKey
	case reasonNotVisible, reasonNotAvailable, reasonNoVisibleAP:
		return OutOfReach
	}
	return Failed
}

// telling reports whether a reason says more than that it failed.
func telling(reason uint32) bool { return problemOf(reason) != Failed }
