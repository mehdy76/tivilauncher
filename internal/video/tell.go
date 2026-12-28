package video

import (
	"context"

	"tivilauncher/internal/signal"
)

const (
	// playingEvent says that PlayingFile changed.
	playingEvent = `Local\TiviLauncherVideoPlaying`
	// leaveEvent is Back in the player.
	leaveEvent = `Local\TiviLauncherVideoLeave`
)

// TellPlaying is for the player. It fails when no launcher listens.
func TellPlaying() error { return signal.Send(playingEvent) }

// AskToLeave is for the player: the launcher shows where the video was chosen, while it
// goes on in the corner. It fails when no launcher listens.
func AskToLeave() error { return signal.Send(leaveEvent) }

// ListenPlaying is for the launcher.
func ListenPlaying(ctx context.Context, changed func()) error {
	return signal.Listen(ctx, playingEvent, changed)
}

// ListenLeave is for the launcher.
func ListenLeave(ctx context.Context, leave func()) error {
	return signal.Listen(ctx, leaveEvent, leave)
}
