package remotemic

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/godbus/dbus/v5"
)

const (
	bluez             = "org.bluez"
	deviceInterface   = "org.bluez.Device1"
	serviceInterface  = "org.bluez.GattService1"
	valueInterface    = "org.bluez.GattCharacteristic1"
	changedMember     = "org.freedesktop.DBus.Properties.PropertiesChanged"
	listObjects       = "org.freedesktop.DBus.ObjectManager.GetManagedObjects"
	bluetoothBaseUUID = "-0000-1000-8000-00805f9b34fb"
)

// objects is all that BlueZ knows: interfaces and their properties, by path.
type objects map[dbus.ObjectPath]map[string]map[string]dbus.Variant

func (o objects) text(path dbus.ObjectPath, of, name string) string {
	text, _ := o[path][of][name].Value().(string)
	return text
}

func (o objects) yes(path dbus.ObjectPath, of, name string) bool {
	yes, _ := o[path][of][name].Value().(bool)
	return yes
}

func (o objects) parent(path dbus.ObjectPath, of, name string) dbus.ObjectPath {
	parent, _ := o[path][of][name].Value().(dbus.ObjectPath)
	return parent
}

// with lists the objects that have an interface, in the order of their paths.
func (o objects) with(name string) []dbus.ObjectPath {
	var paths []dbus.ObjectPath
	for path, interfaces := range o {
		if _, ok := interfaces[name]; ok {
			paths = append(paths, path)
		}
	}
	slices.Sort(paths)
	return paths
}

// isXiaomi reads a Modalias such as bluetooth:v2717p32B2d0100.
func (o objects) isXiaomi(device dbus.ObjectPath) bool {
	return strings.HasPrefix(strings.ToLower(o.text(device, deviceInterface, "Modalias")), "bluetooth:v2717p")
}

// connect returns a connection of its own, for the signals of a link to end with it. They
// are given in the order they came.
func connect(ctx context.Context) (*dbus.Conn, error) {
	bus, err := dbus.ConnectSystemBus(dbus.WithSignalHandler(dbus.NewSequentialSignalHandler()))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrAbsent, err)
	}
	if err := ctx.Err(); err != nil {
		_ = bus.Close()
		return nil, err
	}
	return bus, nil
}

func list(ctx context.Context, bus *dbus.Conn) (objects, error) {
	var found objects
	if err := bus.Object(bluez, "/").CallWithContext(ctx, listObjects, 0).Store(&found); err != nil {
		return nil, fmt.Errorf("list the Bluetooth devices: %w", err)
	}
	return found, nil
}
