package connections

import (
	"context"
	"errors"
)

// profiles are the networks that Windows knows. The tests have some of their own.
type profiles interface {
	// get returns the description of a network, "" when Windows does not know it. A
	// password in it is encrypted by Windows, for this PC.
	get(name string) (description string, flags uint32, err error)
	set(description string, flags uint32) error
	remove(name string) error
	// connect returns once Windows has succeeded or given up.
	connect(ctx context.Context, name string) error
}

// joinNew connects to a network with a new description, and keeps it only if it works.
// before is the network that was in use, if any.
func joinNew(ctx context.Context, p profiles, name, description, before string) error {
	old, flags, err := p.get(name)
	if err != nil {
		return err
	}
	if err := p.set(description, flags); err != nil {
		return err
	}
	failed := p.connect(ctx, name)
	if failed == nil {
		return nil
	}
	// A wrong password would be tried again for ever.
	if old != "" {
		err = p.set(old, flags)
	} else {
		err = p.remove(name)
	}
	return errors.Join(comeBack(ctx, p, failed, name, before), err)
}

// joinKnown connects to a network that Windows has a description of.
func joinKnown(ctx context.Context, p profiles, name, before string) error {
	if failed := p.connect(ctx, name); failed != nil {
		return comeBack(ctx, p, failed, name, before)
	}
	return nil
}

// comeBack connects again to the network that was in use: the phone that serves as the
// remote may be on it.
func comeBack(ctx context.Context, p profiles, failed error, name, before string) error {
	if before != "" && before != name {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), switchTimeout)
		defer cancel()
		_ = p.connect(ctx, before) // what matters is why the other one failed
	}
	return failed
}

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
