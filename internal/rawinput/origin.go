// Package rawinput tells what the keys come from. On Windows, it also reads the remote as
// an ordinary program can once the xiaomi-remote-filter driver presents it as a consumer
// control.
package rawinput

// Origin is what a key comes from.
type Origin int

const (
	// Unknown is for the keys that say nothing: Shift, the volume, and the ghosts of
	// the remote.
	Unknown Origin = iota
	// Injected is a key that a program made: the bridge does for each button of the
	// remote, and the launcher for a phone.
	Injected
	// Typed is a key of a real keyboard.
	Typed
)
