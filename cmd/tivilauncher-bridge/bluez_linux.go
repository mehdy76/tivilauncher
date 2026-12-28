package main

import (
	"context"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"tivilauncher/internal/evdev"
)

// bluezTime bounds the questions to BlueZ: the remote waits meanwhile.
const bluezTime = time.Second

func isRemote(info evdev.Info) bool { return info.ID.IsRemote() }

// unnamed is a Bluetooth device whose numbers BlueZ did not know yet when it made it.
func unnamed(info evdev.Info) bool {
	return info.ID.Bus == evdev.BusBluetooth && info.ID.Vendor == 0 && info.Unique != ""
}

// bluezKnows asks BlueZ whether the device of an address is the remote.
func bluezKnows(address string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), bluezTime)
	defer cancel()
	bus, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
	if err != nil {
		return false
	}
	defer func() { _ = bus.Close() }()
	var objects map[dbus.ObjectPath]map[string]map[string]dbus.Variant
	if bus.Object("org.bluez", "/").CallWithContext(ctx, "org.freedesktop.DBus.ObjectManager.GetManagedObjects", 0).Store(&objects) != nil {
		return false
	}
	for _, interfaces := range objects {
		device := interfaces["org.bluez.Device1"]
		found, _ := device["Address"].Value().(string)
		model, _ := device["Modalias"].Value().(string)
		if strings.EqualFold(found, address) && strings.HasPrefix(strings.ToLower(model), "bluetooth:v2717p32b2") {
			return true
		}
	}
	return false
}
