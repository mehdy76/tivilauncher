// Package config loads the versioned JSON files of the bridge and the launcher.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"strconv"
	"time"

	"tivilauncher/internal/remote"
)

// Version is the only file format understood so far.
const Version = 1

// Bridge is a validated configuration.
type Bridge struct {
	Remote        remote.Config
	FlushInterval time.Duration
}

// file mirrors the JSON document. Names, rather than codes, keep it editable.
type file struct {
	Version          int               `json:"version"`
	Handle           string            `json:"handle"`
	Mapping          map[string]string `json:"mapping"`
	RepeatDelayMS    int               `json:"repeat_delay_ms"`
	RepeatIntervalMS int               `json:"repeat_interval_ms"`
	MaxHoldMS        int               `json:"max_hold_ms"`
	GhostToleranceMS int               `json:"ghost_tolerance_ms"`
	GhostTimeoutMS   int               `json:"ghost_timeout_ms"`
	FlushIntervalMS  int               `json:"flush_interval_ms"`
}

// Default returns the settings used when a field, or the file, is missing.
func Default() Bridge {
	return Bridge{Remote: remote.DefaultConfig(), FlushInterval: 15 * time.Millisecond}
}

// DefaultJSON renders the default settings as an editable file.
func DefaultJSON() []byte {
	data, err := json.MarshalIndent(toFile(Default()), "", "  ")
	if err != nil {
		panic(err) // plain strings and integers always marshal
	}
	return append(data, '\n')
}

// Load reads and validates the file at path.
func Load(path string) (Bridge, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Bridge{}, err
	}
	b, err := Parse(data)
	if err != nil {
		return Bridge{}, fmt.Errorf("%s: %w", path, err)
	}
	return b, nil
}

// Parse validates a document. Missing fields keep their default value; unknown
// ones are errors, since they are most likely typos.
func Parse(data []byte) (Bridge, error) {
	f := toFile(Default())
	f.Version = 0
	if err := decodeStrict(data, &f); err != nil {
		return Bridge{}, err
	}
	if err := checkVersion(f.Version); err != nil {
		return Bridge{}, err
	}
	return f.validate()
}

// decodeStrict tolerates the byte order mark that Windows editors add.
func decodeStrict(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.New("unexpected content after the JSON document")
	}
	return nil
}

func checkVersion(version int) error {
	if version != Version {
		return fmt.Errorf("version is %d, expected %d", version, Version)
	}
	return nil
}

func (f file) validate() (Bridge, error) {
	var errs []error
	handle, err := strconv.ParseUint(f.Handle, 0, 16)
	if err != nil {
		errs = append(errs, fmt.Errorf("handle: %q is not a 16-bit number such as \"0x0030\"", f.Handle))
	}
	mapping := maps.Clone(remote.DefaultConfig().Mapping)
	for buttonName, keyName := range f.Mapping {
		button, buttonErr := remote.ParseButton(buttonName)
		key, keyErr := remote.ParseKey(keyName)
		if err := errors.Join(buttonErr, keyErr); err != nil {
			errs = append(errs, fmt.Errorf("mapping: %w", err))
			continue
		}
		if key == remote.KeyNone {
			delete(mapping, button)
		} else {
			mapping[button] = key
		}
	}
	duration := func(name string, value, low, high int) time.Duration {
		if value < low || value > high {
			errs = append(errs, fmt.Errorf("%s: %d is outside %d-%d", name, value, low, high))
		}
		return time.Duration(value) * time.Millisecond
	}
	b := Bridge{
		Remote: remote.Config{
			Handle:         uint16(handle),
			Mapping:        mapping,
			HoldKeys:       remote.DefaultConfig().HoldKeys,
			HoldDelay:      remote.DefaultConfig().HoldDelay,
			RepeatDelay:    duration("repeat_delay_ms", f.RepeatDelayMS, 100, 5000),
			RepeatInterval: duration("repeat_interval_ms", f.RepeatIntervalMS, 20, 2000),
			MaxHold:        duration("max_hold_ms", f.MaxHoldMS, 1000, 120000),
			GhostTolerance: duration("ghost_tolerance_ms", f.GhostToleranceMS, 10, 1000),
			GhostTimeout:   duration("ghost_timeout_ms", f.GhostTimeoutMS, 50, 2000),
		},
		FlushInterval: duration("flush_interval_ms", f.FlushIntervalMS, 5, 1000),
	}
	return b, errors.Join(errs...)
}

func toFile(b Bridge) file {
	mapping := make(map[string]string)
	for _, button := range remote.AllButtons() {
		mapping[button.String()] = b.Remote.Mapping[button].String()
	}
	return file{
		Version:          Version,
		Handle:           fmt.Sprintf("0x%04X", b.Remote.Handle),
		Mapping:          mapping,
		RepeatDelayMS:    int(b.Remote.RepeatDelay.Milliseconds()),
		RepeatIntervalMS: int(b.Remote.RepeatInterval.Milliseconds()),
		MaxHoldMS:        int(b.Remote.MaxHold.Milliseconds()),
		GhostToleranceMS: int(b.Remote.GhostTolerance.Milliseconds()),
		GhostTimeoutMS:   int(b.Remote.GhostTimeout.Milliseconds()),
		FlushIntervalMS:  int(b.FlushInterval.Milliseconds()),
	}
}
