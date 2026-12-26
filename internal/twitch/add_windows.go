package twitch

import (
	"context"

	"golang.org/x/sys/windows"
)

// addEvent is how the player, another program, asks the launcher to let the user
// choose one more channel. It exists while the launcher runs, in the session of the
// user only.
const addEvent = `Local\TiviLauncherTwitchAdd`

// AskToAdd is for the player. It fails when no launcher listens.
func AskToAdd() error { return askToAdd(addEvent) }

func askToAdd(name string) error {
	wide, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	event, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, wide)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(event) }()
	return windows.SetEvent(event)
}

// OnAdd calls asked each time the player asks, until ctx ends.
func OnAdd(ctx context.Context, asked func()) error { return onAdd(ctx, addEvent, asked) }

func onAdd(ctx context.Context, name string, asked func()) error {
	wide, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	event, err := windows.CreateEvent(nil, 0, 0, wide)
	if event == 0 { // else it may only say that it existed
		return err
	}
	defer func() { _ = windows.CloseHandle(event) }()
	// Wakes the wait below up.
	defer context.AfterFunc(ctx, func() { _ = askToAdd(name) })()
	for {
		if _, err := windows.WaitForSingleObject(event, windows.INFINITE); err != nil {
			return err
		}
		if ctx.Err() != nil {
			return nil
		}
		asked()
	}
}
