package main

import "tivilauncher/internal/connections"

func (l *Launcher) newConnections() {
	shown := func() string {
		l.mu.Lock()
		defer l.mu.Unlock()
		return l.screen
	}
	l.connections = connections.New(l.log.With("source", "connections"), shown, l.publish)
}

// What follows answers with "" or with one of the words of internal/connections. The state
// comes with the snapshots.

// SwitchWiFi turns the Wi-Fi on or off. The page asks before turning it off.
func (l *Launcher) SwitchWiFi(on bool) string { return l.connections.SwitchWiFi(on) }

// JoinWiFi connects to a network of the list. The password is neither kept, nor written in
// the log, nor sent back to the page: only Windows has it.
func (l *Launcher) JoinWiFi(id, password string) string { return l.connections.JoinWiFi(id, password) }

// LeaveWiFi disconnects from the network in use.
func (l *Launcher) LeaveWiFi() string { return l.connections.LeaveWiFi() }

// ForgetWiFi removes a network that Windows knows.
func (l *Launcher) ForgetWiFi(id string) string { return l.connections.ForgetWiFi(id) }

// SwitchBluetooth turns the Bluetooth on or off. The page asks before turning it off.
func (l *Launcher) SwitchBluetooth(on bool) string { return l.connections.SwitchBluetooth(on) }

// SearchBluetooth looks for devices to pair, until it has lasted or the screen closes.
func (l *Launcher) SearchBluetooth() { l.connections.SearchBluetooth() }

// PairBluetooth adds a device that the search has found.
func (l *Launcher) PairBluetooth(id string) string { return l.connections.PairBluetooth(id) }

// AnswerPairing gives the code of a device, or tells whether it shows the right one.
func (l *Launcher) AnswerPairing(typed string, ok bool) { l.connections.AnswerPairing(typed, ok) }

// ForgetBluetooth removes a paired device.
func (l *Launcher) ForgetBluetooth(id string) string { return l.connections.ForgetBluetooth(id) }
