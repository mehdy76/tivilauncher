package remotemic

import "context"

// recordFilter is for the driver xiaomi-remote-filter, which only exists on Windows. The
// remote 2717:32B2 sends its sound as reports of its HID service which it does not declare
// as notifiable: BlueZ, which keeps that service to itself, does not subscribe to them.
func recordFilter(context.Context, func([]int16)) (lost int, err error) { return 0, ErrAbsent }
