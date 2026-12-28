package remotemic

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/godbus/dbus/v5"
)

// closeTime bounds the goodbye to a remote that may be gone.
const closeTime = 500 * time.Millisecond

// bluezLink is a link through BlueZ.
type bluezLink struct {
	bus     *dbus.Conn
	command dbus.ObjectPath
	audio   dbus.ObjectPath
	control dbus.ObjectPath
	kind    string // of write
	signals chan *dbus.Signal
	queue   chan packet
	done    chan struct{}
}

// openLink finds the voice service of a connected remote, the one of a Xiaomi first.
func openLink(ctx context.Context) (link, error) {
	ctx, cancel := context.WithTimeoutCause(ctx, openTime, errTooLong)
	defer cancel()
	l, err := openBluez(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil, context.Cause(ctx)
		}
		return nil, err
	}
	return l, nil
}

func openBluez(ctx context.Context) (l *bluezLink, err error) {
	bus, err := connect(ctx)
	if err != nil {
		return nil, err
	}
	l = &bluezLink{
		bus: bus, signals: make(chan *dbus.Signal, 64),
		queue: make(chan packet, 512), done: make(chan struct{}),
	}
	defer func() {
		if err != nil {
			_ = bus.Close()
		}
	}()
	found, err := list(ctx, bus)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrAbsent, err)
	}
	if err := l.find(found); err != nil {
		return nil, err
	}

	// Listen before asking to send, or the first messages are lost.
	bus.Signal(l.signals)
	for _, path := range []dbus.ObjectPath{l.control, l.audio} {
		if err := bus.AddMatchSignalContext(ctx, dbus.WithMatchSender(bluez), dbus.WithMatchObjectPath(path),
			dbus.WithMatchInterface("org.freedesktop.DBus.Properties"), dbus.WithMatchMember("PropertiesChanged")); err != nil {
			return nil, err
		}
	}
	go l.receive()
	for _, path := range []dbus.ObjectPath{l.control, l.audio} {
		if err := bus.Object(bluez, path).CallWithContext(ctx, valueInterface+".StartNotify", 0).Err; err != nil {
			return nil, fmt.Errorf("listen to the remote: %w", err)
		}
	}
	return l, nil
}

func (l *bluezLink) find(found objects) error {
	var service dbus.ObjectPath
	xiaomi := false
	for _, path := range found.with(serviceInterface) {
		device := found.parent(path, serviceInterface, "Device")
		if found.text(path, serviceInterface, "UUID") != voiceService || !found.yes(device, deviceInterface, "Connected") {
			continue
		}
		if service == "" || !xiaomi && found.isXiaomi(device) {
			service, xiaomi = path, found.isXiaomi(device)
		}
	}
	if service == "" {
		return ErrAbsent
	}
	count := 0
	for _, path := range found.with(valueInterface) {
		if found.parent(path, valueInterface, "Service") != service {
			continue
		}
		switch found.text(path, valueInterface, "UUID") {
		case toRemote:
			l.command, l.kind = path, "request"
			flags, _ := found[path][valueInterface]["Flags"].Value().([]string)
			if slices.Contains(flags, "write-without-response") {
				l.kind = "command"
			}
		case fromAudio:
			l.audio = path
		case fromControl:
			l.control = path
		default:
			continue
		}
		count++
	}
	if count != 3 {
		return fmt.Errorf("the voice service has %d of its 3 characteristics", count)
	}
	return nil
}

// receive ends with the connection, which closes the signals.
func (l *bluezLink) receive() {
	defer close(l.done)
	for signal := range l.signals {
		if signal.Name != changedMember || len(signal.Body) < 2 || (signal.Path != l.audio && signal.Path != l.control) {
			continue
		}
		changed, _ := signal.Body[1].(map[string]dbus.Variant)
		data, ok := changed["Value"].Value().([]byte)
		if !ok {
			continue // Notifying, for instance
		}
		select {
		case l.queue <- packet{audio: signal.Path == l.audio, data: data[:min(len(data), maxFrame)]}:
		default: // as on Windows: never make the system wait
		}
	}
}

func (l *bluezLink) packets() <-chan packet { return l.queue }

// write sends one command of the voice protocol, the only thing ever written.
func (l *bluezLink) write(data []byte) error {
	ctx, cancel := context.WithTimeoutCause(context.Background(), openTime, errTooLong)
	defer cancel()
	options := map[string]dbus.Variant{"type": dbus.MakeVariant(l.kind)}
	err := l.bus.Object(bluez, l.command).CallWithContext(ctx, valueInterface+".WriteValue", 0, data, options).Err
	if errors.Is(err, context.DeadlineExceeded) {
		return errTooLong
	}
	return err
}

// close leaves the remote as it was: subscribed to nothing.
func (l *bluezLink) close() {
	ctx, cancel := context.WithTimeout(context.Background(), closeTime)
	defer cancel()
	for _, path := range []dbus.ObjectPath{l.audio, l.control} {
		_ = l.bus.Object(bluez, path).CallWithContext(ctx, valueInterface+".StopNotify", 0).Err
	}
	_ = l.bus.Close()
	<-l.done
}
