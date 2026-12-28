// Package volume changes the volume of the default audio output. The desktop
// normally handles the volume keys; without it, somebody else has to.
package volume

import (
	"fmt"
	"math"
	"slices"

	"tivilauncher/internal/pulse"
)

// steps is how many presses go from silence to full, as on most outputs of Windows.
const steps = 50

// Step raises or lowers the volume by one step, like the keys do. Raising it
// also turns the sound back on.
func Step(up bool) error {
	return withSink(func(c *pulse.Client, sink pulse.Device) error {
		step := int(math.Round(float64(loudest(sink)) * steps / pulse.Norm))
		if up {
			step++
		} else {
			step--
		}
		// The server allows more than 100 %, which nothing here offers.
		if err := setLevel(c, sink, float32(max(0, min(steps, step)))/steps); err != nil || !up {
			return err
		}
		return c.SetSinkMute(sink.Index, false)
	})
}

// Set chooses the volume, in percent, and turns the sound back on unless it is 0.
func Set(percent int) error {
	if percent < 0 || percent > 100 {
		return fmt.Errorf("volume: %d %% is out of range", percent)
	}
	return withSink(func(c *pulse.Client, sink pulse.Device) error {
		if err := setLevel(c, sink, float32(percent)/100); err != nil || percent == 0 {
			return err
		}
		return c.SetSinkMute(sink.Index, false)
	})
}

// Level is the volume, from 0 to 1.
func Level() (level float32, err error) {
	err = withSink(func(_ *pulse.Client, sink pulse.Device) error {
		level = min(1, float32(loudest(sink))/pulse.Norm)
		return nil
	})
	return level, err
}

// SetLevel is Set, from 0 to 1, without turning a muted sound back on.
func SetLevel(level float32) error {
	if !(level >= 0 && level <= 1) {
		return fmt.Errorf("volume: level %v is out of range", level)
	}
	return withSink(func(c *pulse.Client, sink pulse.Device) error { return setLevel(c, sink, level) })
}

// ToggleMute turns the sound off, or back on.
func ToggleMute() error {
	return withSink(func(c *pulse.Client, sink pulse.Device) error {
		return c.SetSinkMute(sink.Index, !sink.Muted)
	})
}

// loudest is the volume of the slider: that of the loudest channel.
func loudest(sink pulse.Device) uint32 {
	if len(sink.Volumes) == 0 {
		return 0
	}
	return slices.Max(sink.Volumes)
}

// setLevel moves every channel, and keeps the balance between them.
func setLevel(c *pulse.Client, sink pulse.Device, level float32) error {
	target, from := math.Round(float64(level)*pulse.Norm), float64(loudest(sink))
	volumes := make([]uint32, len(sink.Volumes))
	for i, v := range sink.Volumes {
		share := 1.0
		if from > 0 {
			share = float64(v) / from
		}
		volumes[i] = uint32(math.Round(target * share))
	}
	return c.SetSinkVolume(sink.Index, volumes)
}

// withSink looks the output up each time: it changes with the TV's state.
func withSink(f func(c *pulse.Client, sink pulse.Device) error) error {
	c, err := pulse.Dial("TiviLauncher")
	if err != nil {
		return err
	}
	defer c.Close()
	sink, err := c.Sink(pulse.DefaultSink)
	if err != nil {
		return fmt.Errorf("volume: no audio output: %w", err)
	}
	return f(c, sink)
}
