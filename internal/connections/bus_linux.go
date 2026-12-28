package connections

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"
)

// bus is a connection to the system bus, made when first needed. The tests give
// it a private one.
type bus struct {
	connect func() (*dbus.Conn, error)

	mu   sync.Mutex
	conn *dbus.Conn
}

func (b *bus) dial() (*dbus.Conn, error) {
	if b.connect != nil {
		return b.connect()
	}
	return dbus.ConnectSystemBus()
}

// get returns the connection that is kept from one look to the next.
func (b *bus) get() (*dbus.Conn, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.conn != nil && b.conn.Connected() {
		return b.conn, nil
	}
	conn, err := b.dial()
	if err != nil {
		return nil, errors.Join(errMissing, err) // no D-Bus, so neither service
	}
	b.conn = conn
	return conn, nil
}

type properties map[string]dbus.Variant

// value is a property, or the zero value when it is missing or of another type.
func value[T any](p properties, name string) T {
	v, _ := p[name].Value().(T)
	return v
}

func call(ctx context.Context, conn *dbus.Conn, service string, path dbus.ObjectPath, method string, args ...any) *dbus.Call {
	return conn.Object(service, path).CallWithContext(ctx, method, 0, args...)
}

func allProperties(ctx context.Context, conn *dbus.Conn, service string, path dbus.ObjectPath, iface string) (properties, error) {
	var found properties
	err := call(ctx, conn, service, path, "org.freedesktop.DBus.Properties.GetAll", iface).Store(&found)
	return found, err
}

func setProperty(ctx context.Context, conn *dbus.Conn, service string, path dbus.ObjectPath, iface, name string, v any) error {
	return call(ctx, conn, service, path, "org.freedesktop.DBus.Properties.Set", iface, name, dbus.MakeVariant(v)).Err
}

// errorName is that of the error that a service answered with.
func errorName(err error) string {
	var answered dbus.Error
	if errors.As(err, &answered) {
		return answered.Name
	}
	return ""
}

// absent reports whether nobody answers for a service.
func absent(err error) bool {
	name := errorName(err)
	return strings.HasSuffix(name, ".ServiceUnknown") || strings.HasSuffix(name, ".NameHasNoOwner") || strings.Contains(name, ".Spawn.")
}

// denied reports whether polkit, or the policy of the bus, said no.
func denied(err error) bool {
	name := errorName(err)
	for _, end := range []string{".PermissionDenied", ".AccessDenied", ".NotAuthorized", ".NotPermitted"} {
		if strings.HasSuffix(name, end) {
			return true
		}
	}
	return false
}

func refused(err error) error {
	if denied(err) {
		return Problem(Refused)
	}
	return err
}
