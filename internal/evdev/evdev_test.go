package evdev

import (
	"bytes"
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"testing"
	"testing/iotest"
	"time"

	"tivilauncher/internal/remote"
)

func TestParse(t *testing.T) {
	// 100.25 s, EV_MSC, MSC_SCAN, usage 28 of the keyboard page.
	data, err := hex.DecodeString("6400000000000000" + "90d0030000000000" + "0400" + "0400" + "28000700")
	if err != nil {
		t.Fatal(err)
	}
	want := Event{100*time.Second + 250*time.Millisecond, TypeMisc, MiscScan, 0x70028}
	if got := parse(data); got != want {
		t.Errorf("%+v", got)
	}
	if got := Append(nil, want); !bytes.Equal(got, data) {
		t.Errorf("% x", got)
	}
	if e := parse(Append(nil, Event{Type: TypeAbs, Value: -5})); e.Value != -5 {
		t.Errorf("%+v", e)
	}
}

func TestFrames(t *testing.T) {
	a, b := Event{Type: TypeKey, Code: 28, Value: 1}, Event{Type: TypeKey, Code: 28}
	data := AppendFrame(nil, a, b)
	data = AppendFrame(data, a)
	data = Append(data, b) // lost with what follows, until the end of the frame
	data = Append(data, Event{Type: TypeSyn, Code: synDropped})
	data = AppendFrame(data, a)
	data = AppendFrame(data, b)
	data = append(data, 1, 2, 3)
	for name, from := range map[string]io.Reader{
		"at once": bytes.NewReader(data), "byte by byte": iotest.OneByteReader(bytes.NewReader(data)),
	} {
		r := reader{from: from}
		for i, want := range []Frame{{Events: []Event{a, b}}, {Events: []Event{a}}, {Dropped: true}, {Events: []Event{b}}} {
			got, err := r.next()
			if err != nil || got.Dropped != want.Dropped || !slices.Equal(got.Events, want.Events) {
				t.Errorf("%s, frame %d: %+v, %v", name, i, got, err)
			}
		}
		if _, err := r.next(); !errors.Is(err, io.EOF) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestFrameWithoutEnd(t *testing.T) {
	r := reader{from: bytes.NewReader(bytes.Repeat(Append(nil, Event{Type: TypeKey}), maxFrame+1))}
	if _, err := r.next(); !errors.Is(err, errFrame) {
		t.Error(err)
	}
}

func TestCodes(t *testing.T) {
	set := CodesOf(0, 28, 0x2FF)
	if !set.Has(0) || !set.Has(28) || !set.Has(0x2FF) || set.Has(27) || set.Has(0xFFFF) || (Codes)(nil).Has(0) {
		t.Error("wrong set")
	}
}

// The launcher grabs these by the codes of X11, which docs/linux.md gives.
func TestKeyCodes(t *testing.T) {
	seen := map[uint16]remote.Key{}
	for _, key := range remote.AllKeys() {
		code, ok := KeyCode(key)
		if !ok || code+8 > 255 || seen[code] != 0 {
			t.Errorf("%v: %d, %v, as %v", key, code, ok, seen[code])
		}
		seen[code] = key
	}
	for key, x11 := range map[remote.Key]uint16{remote.KeyF24: 202, remote.KeyF23: 201, remote.KeyF21: 199, remote.KeyF20: 198} {
		if code, _ := KeyCode(key); code+8 != x11 {
			t.Errorf("%v: %d", key, code+8)
		}
	}
}
