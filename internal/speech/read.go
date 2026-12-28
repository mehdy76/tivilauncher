package speech

import (
	"bufio"
	"fmt"
	"io"
	"os"
)

// Read is the process that speaks: it says each line of in, until its end. It
// changes the current directory. Ending the process stops the voice at once.
func Read(dir, voice string, in io.Reader) error {
	if err := os.Chdir(dir); err != nil {
		return err
	}
	reference, err := readVoice(recording(voice))
	if err != nil {
		return fmt.Errorf("voice %q: %w", voice, err)
	}
	e, err := load()
	if err != nil {
		return err
	}
	defer e.close()
	// The model studies the voice the first time: better now than once there is
	// something to say.
	if err := e.say("Bonjour.", reference, nil); err != nil {
		return err
	}
	var out *player
	lines := bufio.NewScanner(in)
	for lines.Scan() {
		if out == nil { // not before: opening it may wake an amplifier
			if out, err = openPlayer(); err != nil {
				return err
			}
			defer out.finish()
		}
		var failed error
		err := e.say(lines.Text(), reference, func(samples []float32) {
			if failed == nil {
				failed = out.add(samples)
			}
		})
		if err != nil {
			return err
		}
		if failed != nil {
			return failed
		}
		out.start()
	}
	return lines.Err()
}
