package voice

import (
	"context"
	"encoding/binary"
	"errors"
	"slices"

	"tivilauncher/internal/pulse"
)

// pieceBytes is 50 ms of sound.
const pieceBytes = Rate / 20 * 2

// pcMicrophone is the default microphone of the session.
type pcMicrophone struct{}

func (pcMicrophone) Name() string { return "pc" }

var errUnplugged = errors.New("the microphone is gone")

func (pcMicrophone) Record(ctx context.Context, emit func([]int16)) error {
	client, err := pulse.Dial("TiviLauncher")
	if err != nil {
		return &Error{NoMicrophone, err}
	}
	defer client.Close()
	source, err := microphone(client)
	if err != nil {
		return err
	}
	record, err := client.Record(pulse.RecordOptions{
		Source: source, Format: pulse.S16LE, Rate: Rate, Fragment: pieceBytes, DirectOn: pulse.Invalid,
	})
	if err != nil {
		return err
	}
	defer record.Close()
	emit(nil)
	var rest []byte // half a sample
	for {
		select {
		case <-ctx.Done():
			return nil
		case piece, more := <-record.Pieces():
			if !more {
				return errUnplugged
			}
			piece = append(rest, piece...)
			samples := make([]int16, len(piece)/2)
			for i := range samples {
				samples[i] = int16(binary.LittleEndian.Uint16(piece[2*i:]))
			}
			rest = slices.Clone(piece[2*len(samples):])
			emit(samples)
		}
	}
}

// microphone is the source to record. Without any, the default one is what an
// output plays: the TV must not hear itself.
func microphone(client *pulse.Client) (uint32, error) {
	source, err := client.Source(pulse.DefaultSource)
	if err == nil && source.Monitor == pulse.Invalid {
		return source.Index, nil
	}
	sources, err := client.Sources()
	if err != nil {
		return 0, err
	}
	for _, s := range sources {
		if s.Monitor == pulse.Invalid {
			return s.Index, nil
		}
	}
	return 0, &Error{Code: NoMicrophone}
}
