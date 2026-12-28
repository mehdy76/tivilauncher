// Package sound turns the sound of one program off and on, as the volume mixer
// of Windows does.
package sound

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"tivilauncher/internal/pulse"
)

// Mute turns the sound of the program exe off or on, that of the programs it
// started included, and returns how many audio streams it found. There is none
// before the program first plays something.
//
// The server remembers the choice for the next stream of the same program, even
// after a restart: turn the sound on again when done.
func Mute(exe string, muted bool) (found int, err error) {
	err = eachStream(exe, func(c *pulse.Client, input pulse.SinkInput) error {
		if err := c.SetSinkInputMute(input.Index, muted); err != nil {
			return err
		}
		found++
		return nil
	})
	return found, err
}

const (
	peakRate = 25 // measures of one second, as the mixers ask
	// The first measure of PulseAudio comes once its output has played what it
	// held, more than a second for some; PipeWire answers at once.
	firstMeasure = 1500 * time.Millisecond
	// listening is long enough for a few more, and short for who waits.
	listening = 250 * time.Millisecond
)

// Heard reports whether the program exe, or one that it started, makes a sound right now.
// Between two words of a film, none does.
func Heard(exe string) (heard bool, err error) {
	err = eachStream(exe, func(c *pulse.Client, input pulse.SinkInput) error {
		if heard || input.Muted || input.Corked {
			return nil
		}
		// The server has no meter to read: it records what this stream sends to its
		// output, one peak at a time. Nothing is kept of it.
		sink, err := sinkOf(c, input.Sink)
		if err != nil {
			return err
		}
		record, err := c.Record(pulse.RecordOptions{
			Source: sink.Monitor, Format: pulse.Float32LE, Rate: peakRate, Fragment: 4, DirectOn: input.Index, Peaks: true,
		})
		if err != nil {
			return err
		}
		defer record.Close()
		heard = loud(record.Pieces())
		return nil
	})
	return heard, err
}

func sinkOf(c *pulse.Client, index uint32) (pulse.Device, error) {
	sinks, err := c.Sinks()
	if err != nil {
		return pulse.Device{}, err
	}
	i := slices.IndexFunc(sinks, func(d pulse.Device) bool { return d.Index == index })
	if i < 0 {
		return pulse.Device{}, fmt.Errorf("sound: no output %d", index)
	}
	return sinks[i], nil
}

// loud waits for a peak above silence, for a moment.
func loud(pieces <-chan []byte) bool {
	timeout := time.After(firstMeasure)
	for measures := 0; measures < 4; {
		select {
		case piece, more := <-pieces:
			if !more {
				return false
			}
			if measures == 0 {
				timeout = time.After(listening)
			}
			for ; len(piece) >= 4; piece = piece[4:] {
				if math.Abs(float64(math.Float32frombits(binary.LittleEndian.Uint32(piece)))) > silence {
					return true
				}
				measures++
			}
		case <-timeout:
			return false
		}
	}
	return false
}

// eachStream calls f for every stream that the program exe plays, silent ones
// included. An error does not stop it.
func eachStream(exe string, f func(c *pulse.Client, input pulse.SinkInput) error) error {
	if exe == "" { // an application that is not there
		return nil
	}
	exe = filepath.Clean(exe)
	c, err := pulse.Dial("TiviLauncher")
	if err != nil {
		return err
	}
	defer c.Close()
	inputs, err := c.SinkInputs()
	if err != nil {
		return err
	}
	var clients map[uint32]map[string]string
	var errs []error
	for _, input := range inputs {
		pid := input.Properties[processID]
		if pid == "" { // some servers only say it of the connection
			if clients == nil {
				if clients, err = c.Clients(); err != nil {
					return err
				}
			}
			pid = clients[input.Client][processID]
		}
		number, err := strconv.ParseUint(pid, 10, 32)
		if err != nil || !runs(uint32(number), exe, lookUp) {
			continue
		}
		errs = append(errs, f(c, input))
	}
	return errors.Join(errs...)
}

const processID = "application.process.id"

// process is what tells programs and their parents apart.
type process struct {
	image   string
	parent  uint32
	started int64    // in ticks since the start of the PC
	args    []string // the first two of its command
}

// is reports whether a process runs exe. A script runs as its interpreter, whose
// command then names it.
func (p process) is(exe string) bool {
	if p.image == exe || slices.Contains(p.args, exe) {
		return true
	}
	real, err := filepath.EvalSymlinks(exe)
	return err == nil && p.image == real
}

func lookUp(pid uint32) (process, error) {
	dir := "/proc/" + strconv.FormatUint(uint64(pid), 10)
	stat, err := os.ReadFile(dir + "/stat")
	if err != nil {
		return process{}, err
	}
	p, err := readStat(stat)
	if err != nil {
		return process{}, err
	}
	// The link of a program of another user cannot be read: it is not ours, but
	// its parents still count.
	if image, err := os.Readlink(dir + "/exe"); err == nil {
		p.image = strings.TrimSuffix(image, " (deleted)") // replaced by an update
	}
	if line, err := os.ReadFile(dir + "/cmdline"); err == nil {
		for _, arg := range bytes.SplitN(line, []byte{0}, 3)[:min(2, bytes.Count(line, []byte{0}))] {
			p.args = append(p.args, string(arg))
		}
	}
	return p, nil
}

// readStat finds the parent and the start in /proc/<pid>/stat. The name of the
// program, between parentheses, may hold anything.
func readStat(stat []byte) (process, error) {
	fields := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))
	if len(fields) < 20 {
		return process{}, errors.New("sound: unreadable stat")
	}
	parent, err := strconv.ParseUint(fields[1], 10, 32)
	if err != nil {
		return process{}, err
	}
	started, err := strconv.ParseInt(fields[19], 10, 64)
	return process{parent: uint32(parent), started: started}, err
}
