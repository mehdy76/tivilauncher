package twitch

import (
	"context"

	"tivilauncher/internal/signal"
)

// addEvent is how the player, another program, asks the launcher to let the user
// choose one more channel. It exists while the launcher runs.
const addEvent = `Local\TiviLauncherTwitchAdd`

// leaveEvent is the same for Back: the user goes to the list, and the stream goes on.
const leaveEvent = `Local\TiviLauncherTwitchLeave`

// streamsEvent says that PlayingFile changed.
const streamsEvent = `Local\TiviLauncherTwitchStreams`

// AskToAdd is for the player. It fails when no launcher listens.
func AskToAdd() error { return signal.Send(addEvent) }

// OnAdd calls asked each time the player asks, until ctx ends.
func OnAdd(ctx context.Context, asked func()) error { return signal.Listen(ctx, addEvent, asked) }

// AskToLeave is for the player. It fails when no launcher listens.
func AskToLeave() error { return signal.Send(leaveEvent) }

// OnLeave calls asked each time the player asks, until ctx ends.
func OnLeave(ctx context.Context, asked func()) error { return signal.Listen(ctx, leaveEvent, asked) }

// TellStreams is for the player. It fails when no launcher listens.
func TellStreams() error { return signal.Send(streamsEvent) }

// OnStreams calls told each time the player shows other channels, until ctx ends.
func OnStreams(ctx context.Context, told func()) error { return signal.Listen(ctx, streamsEvent, told) }
