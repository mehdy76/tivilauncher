package remote

import (
	"bytes"
	"slices"
	"testing"
)

var junk = []byte{0x04, 0x3E, 0x0B, 0x00, 0x04, 0x00, 0x99, 0xFF}

func TestParseFixture(t *testing.T) {
	f := loadFixture(t)
	seen := map[Button]bool{}
	for _, fb := range f.Buttons {
		t.Run(fb.Name, func(t *testing.T) {
			seen[fb.button] = true
			for report, want := range map[string]Button{fb.Press: fb.button, fb.Release: ButtonNone} {
				raw := frame(t, f.Handle, report)
				for name, payload := range map[string][]byte{
					"bare":       raw,
					"surrounded": slices.Concat(junk, raw, junk),
				} {
					got, ok := ParseNotification(payload)
					if !ok || got != (Report{Handle: f.Handle, Button: want}) {
						t.Errorf("%s: got %+v %v, want %v", name, got, ok, want)
					}
				}
				for n := range len(raw) {
					// Capped so that reading past the truncation panics.
					if _, ok := ParseNotification(raw[:n:n]); ok {
						t.Errorf("accepted a frame truncated to %d bytes", n)
					}
				}
			}
		})
	}
	if len(seen) != len(AllButtons()) {
		t.Errorf("fixture covers %d buttons", len(seen))
	}
}

func TestParseRejects(t *testing.T) {
	const handle = 0x0030
	valid := frame(t, handle, "0000280000000000")
	with := func(index int, value byte) []byte {
		b := bytes.Clone(valid)
		b[index] = value
		return b
	}
	cases := map[string][]byte{
		"modifier":     with(valueOffset, 0x02),
		"reserved":     with(valueOffset+1, 0x01),
		"second key":   with(keyOffset+1, 0x4F),
		"last key":     with(frameLength-1, 0x04),
		"unknown key":  with(keyOffset, 0x04),
		"menu key":     with(keyOffset, 0x65),
		"wrong length": with(0, 0x0A),
		"wrong cid":    with(2, 0x05),
		"wrong opcode": with(4, 0x1D),
		"empty":        nil,
	}
	for name, payload := range cases {
		t.Run(name, func(t *testing.T) {
			if got, ok := ParseNotification(payload); ok {
				t.Errorf("accepted: %+v", got)
			}
			// A rejected candidate must not hide a later valid frame.
			next := frame(t, handle, "0000500000000000")
			got, ok := ParseNotification(slices.Concat(payload, next))
			if !ok || got.Button != ButtonLeft {
				t.Errorf("following frame: got %+v %v", got, ok)
			}
		})
	}
}

func TestParseOverlappingCandidate(t *testing.T) {
	// The second frame starts inside the rejected first one.
	payload := slices.Concat(framePrefix, []byte{0x30, 0x00}, frame(t, 0x1234, "0000520000000000"))
	got, ok := ParseNotification(payload)
	if !ok || got != (Report{Handle: 0x1234, Button: ButtonUp}) {
		t.Errorf("got %+v %v", got, ok)
	}
}

func TestParseDoesNotAllocate(t *testing.T) {
	valid := slices.Concat(junk, frame(t, 0x0030, "0000280000000000"))
	rejected := frame(t, 0x0030, "0200280000000000")
	for name, payload := range map[string][]byte{"valid": valid, "rejected": rejected, "junk": junk} {
		if n := testing.AllocsPerRun(100, func() { ParseNotification(payload) }); n != 0 {
			t.Errorf("%s: %v allocations", name, n)
		}
	}
}

func FuzzParseNotification(f *testing.F) {
	for _, fb := range loadFixture(f).Buttons {
		f.Add(frame(f, 0x0030, fb.Press))
	}
	f.Add(junk)
	f.Fuzz(func(t *testing.T, payload []byte) {
		got, ok := ParseNotification(payload)
		if !ok {
			if got != (Report{}) {
				t.Fatal("non-zero report on failure")
			}
			return
		}
		if got.Button >= buttonCount || len(payload) < frameLength || !bytes.Contains(payload, framePrefix) {
			t.Fatal("impossible report")
		}
	})
}

func TestNames(t *testing.T) {
	for got, want := range map[string]string{
		ButtonOK.String():       "ok",
		ButtonVolumeUp.String(): "volume-up",
		ButtonNone.String():     "none",
		Button(200).String():    "button(200)",
		KeyF24.String():         "f24",
		Key(0x41).String():      "vk(0x41)",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestParseReport(t *testing.T) {
	report := func(code byte) []byte { return []byte{1, 0, 0, code, 0, 0, 0, 0, 0} }
	codes := map[byte]Button{
		0x00: ButtonNone, 0x28: ButtonOK, 0x3E: ButtonMic, 0x4A: ButtonHome, 0x4F: ButtonRight, 0x50: ButtonLeft, 0x51: ButtonDown,
		0x52: ButtonUp, 0x66: ButtonPower, 0x80: ButtonVolumeUp, 0x81: ButtonVolumeDown, 0xF1: ButtonBack,
	}
	if len(codes) != len(AllButtons())+1 {
		t.Errorf("%d codes", len(codes))
	}
	for code, want := range codes {
		if got, ok := ParseReport(report(code)); !ok || got != want {
			t.Errorf("%#x: %v, %v", code, got, ok)
		}
	}
	other := report(0x28)
	other[0] = 2
	for name, bad := range map[string][]byte{
		"identifier": other, "unknown code": report(0x04), "short": report(0x28)[:8], "long": append(report(0x28), 0), "empty": nil,
	} {
		if got, ok := ParseReport(bad); ok {
			t.Errorf("%s: accepted as %v", name, got)
		}
	}
}
