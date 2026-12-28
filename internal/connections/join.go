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
	connector
}

// connector joins a network that the system knows.
type connector interface {
	// connect returns once the system has succeeded or given up.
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
func joinKnown(ctx context.Context, p connector, name, before string) error {
	if failed := p.connect(ctx, name); failed != nil {
		return comeBack(ctx, p, failed, name, before)
	}
	return nil
}

// comeBack connects again to the network that was in use: the phone that serves as the
// remote may be on it.
func comeBack(ctx context.Context, p connector, failed error, name, before string) error {
	if before != "" && before != name {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), switchTimeout)
		defer cancel()
		_ = p.connect(ctx, before) // what matters is why the other one failed
	}
	return failed
}
