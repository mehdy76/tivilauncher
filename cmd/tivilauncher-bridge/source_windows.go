package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"tivilauncher/internal/bridgestate"
	"tivilauncher/internal/etw"
	"tivilauncher/internal/programs"
	"tivilauncher/internal/qpc"
	"tivilauncher/internal/rawinput"
	"tivilauncher/internal/remote"
	"tivilauncher/internal/remotefilter"
)

// source is where the reports of the remote come from. Both see every press while
// the filter serves the remote, so the engine must only ever be given one.
type source int

const (
	sourceTrace  source = iota // the Bluetooth trace, with the wrong keys of Windows to suppress
	sourceFilter               // the driver xiaomi-remote-filter, which causes no wrong key
)

func (s source) String() string {
	return [...]string{"bluetooth trace", "driver"}[s]
}

// sourceCheck is how often to look for another driver: pairing again or an update
// of Windows may change it.
const sourceCheck = 5 * time.Second

var (
	errNoSource = fmt.Errorf("the driver xiaomi-remote-filter does not serve the remote, and Bluetooth tracing is off\n"+
		"Install the driver again with the setup or, as administrator, run \"%s tracing on\", then restart Windows", programs.Bridge)
	errSourceChanged = errors.New("the driver of the remote changed")
)

// chooseSource prefers the driver. tracing is nil when the trace is on. packaged
// tells whether Windows holds the driver for a remote to be paired.
func chooseSource(state remotefilter.State, tracing error, packaged func() bool) (source, error) {
	switch {
	case state.Active():
		return sourceFilter, nil
	case tracing == nil:
		return sourceTrace, nil
	case !state.Paired && packaged():
		return sourceFilter, nil
	}
	return 0, fmt.Errorf("%w (%w)", errNoSource, tracing)
}

func currentSource() (source, error) {
	state, err := remotefilter.Detect()
	if err != nil {
		return 0, err
	}
	return chooseSource(state, etw.CheckBluetoothTracing(), func() bool { return remotefilter.Installed() != "" })
}

// mustSwitch tells whether what was found ends a run on the source in use.
func mustSwitch(used, found source, err error) bool {
	if err != nil {
		// Turning the trace off only counts from the next start of Windows, and
		// failing to look says nothing.
		return used == sourceFilter && errors.Is(err, errNoSource)
	}
	return used != found
}

// watchSource closes changed when the bridge must choose again.
func watchSource(ctx context.Context, used source, changed chan<- struct{}) {
	ticker := time.NewTicker(sourceCheck)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if found, err := currentSource(); mustSwitch(used, found, err) {
				close(changed)
				return
			}
		}
	}
}

// reader is a running source.
type reader interface {
	Done() <-chan struct{}
	Err() error // once Done is closed
	Stop() error
}

// open starts a source, which calls deliver on a thread of its own.
func (b *bridge) open(from source, deliver func(remote.Report, time.Duration)) (reader, error) {
	if from == sourceFilter {
		// Of a bridge that was killed: nobody reads it, yet it records Bluetooth
		// traffic. Without the rights to end it, the driver can still be read.
		if err := etw.StopByName(bridgestate.TraceSession); err != nil {
			b.log.Warn("cannot look for a leftover trace", "error", err)
		}
		return rawinput.Start(func(report []byte) {
			if button, ok := remote.ParseReport(report); ok {
				// The attribute handle is not known here, and only the remote is heard.
				deliver(remote.Report{Handle: b.cfg.Handle, Button: button}, qpc.Now())
			}
		})
	}
	return etw.Start(bridgestate.TraceSession, etw.BthPort, b.flush, func(payload []byte, at time.Duration) {
		if report, ok := remote.ParseNotification(payload); ok {
			deliver(report, at)
		}
	})
}

// stopTracing turns off the trace that the driver replaces, now that a button did
// come through, if the setup was allowed to.
func (b *bridge) stopTracing() {
	stopped, err := etw.StopTracingIfAllowed()
	if err != nil {
		b.log.Error("cannot turn Bluetooth tracing off", "error", err)
	} else if stopped {
		b.log.Info("the driver works: Bluetooth tracing is off from the next start of Windows")
	}
}
