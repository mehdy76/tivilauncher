package gamepad

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"
)

// rig drives a machine with a clock and controllers made up by the test.
type rig struct {
	t     *testing.T
	m     *machine
	now   time.Duration
	pads  [slots]*state
	reads int
}

func newRig(t *testing.T) *rig {
	r := &rig{t: t}
	r.m = &machine{read: func(slot int) (state, bool) {
		r.reads++
		if r.pads[slot] == nil {
			return state{}, false
		}
		return *r.pads[slot], true
	}}
	return r
}

// plugged returns a rig with that many controllers, already seen at rest.
func plugged(t *testing.T, n int) *rig {
	r := newRig(t)
	for i := range n {
		r.pads[i] = &state{}
	}
	r.m.poll(0)
	return r
}

func (r *rig) set(slot int, s state) {
	s.packet = r.pads[slot].packet + 1
	r.pads[slot] = &s
}

func text(events []Event) string {
	var parts []string
	for _, e := range events {
		if e.Kind == Connected || e.Kind == Disconnected {
			parts = append(parts, fmt.Sprintf("%v:%d", e.Kind, e.Controllers))
		} else {
			parts = append(parts, fmt.Sprintf("%v:%v", e.Kind, e.Button))
		}
	}
	return strings.Join(parts, " ")
}

// after polls once, d later, and checks what comes out.
func (r *rig) after(d time.Duration, want string) {
	r.t.Helper()
	r.now += d
	if got := text(r.m.poll(r.now)); got != want {
		r.t.Errorf("at %v: got %q, want %q", r.now, got, want)
	}
}

func (r *rig) next(want string) {
	r.t.Helper()
	r.after(pollInterval, want)
}

func stick(x, y int16) state { return state{leftX: x, leftY: y} }
func buttons(b uint16) state { return state{buttons: b} }

func TestStateLayout(t *testing.T) {
	if size := unsafe.Sizeof(state{}); size != 16 {
		t.Fatalf("XINPUT_STATE is 16 bytes, not %d", size)
	}
}

func TestEveryButton(t *testing.T) {
	r := plugged(t, 1)
	for _, d := range digital {
		r.set(0, buttons(d.mask))
		r.next("Press:" + d.button.String())
		r.set(0, state{})
		r.next("Release:" + d.button.String())
	}
}

func TestStickHysteresis(t *testing.T) {
	r := plugged(t, 1)
	r.set(0, stick(stickPress-1, 0))
	r.next("")
	r.set(0, stick(stickPress, 0))
	r.next("Press:Right")
	r.set(0, stick(stickRelease, 0))
	r.next("")
	r.set(0, stick(stickRelease-1, 0))
	r.next("Release:Right")
	r.set(0, stick(stickPress-1, 0))
	r.next("")
}

func TestStickExtremes(t *testing.T) {
	r := plugged(t, 1)
	r.set(0, stick(-32768, 0))
	r.next("Press:Left")
	r.set(0, stick(32767, 0))
	r.next("Release:Left Press:Right")
	r.set(0, stick(0, -32768))
	r.next("Release:Right Press:Down")
	r.set(0, stick(0, 32767))
	r.next("Release:Down Press:Up")
}

func TestStickDiagonal(t *testing.T) {
	r := plugged(t, 1)
	r.set(0, stick(20000, 21000))
	r.next("Press:Up") // the dominant axis only
	r.set(0, stick(21000, 20000))
	r.next("") // not enough of a lead to turn
	r.set(0, stick(20000+stickTurn, 20000))
	r.next("Release:Up Press:Right")
	r.set(0, stick(20000, 21000))
	r.next("")
}

func TestPadDiagonal(t *testing.T) {
	r := plugged(t, 1)
	r.set(0, buttons(padUp|padRight))
	r.next("Press:Up")
	r.set(0, buttons(padRight))
	r.next("Release:Up Press:Right")
	r.set(0, buttons(padUp|padRight))
	r.next("") // the direction held stays
	r.set(0, buttons(padUp))
	r.next("Release:Right Press:Up")
}

func TestPadBeforeStick(t *testing.T) {
	r := plugged(t, 1)
	r.set(0, stick(32767, 0))
	r.next("Press:Right")
	r.set(0, state{buttons: padDown, leftX: 32767})
	r.next("Release:Right Press:Down")
	r.set(0, stick(32767, 0))
	r.next("Release:Down Press:Right")
}

func TestTriggers(t *testing.T) {
	r := plugged(t, 1)
	r.set(0, state{leftTrigger: triggerPress - 1, rightTrigger: triggerPress})
	r.next("Press:RT")
	r.set(0, state{leftTrigger: triggerPress, rightTrigger: triggerRelease + 1})
	r.next("Press:LT")
	r.set(0, state{leftTrigger: triggerRelease + 1, rightTrigger: triggerRelease})
	r.next("Release:RT")
	r.set(0, state{})
	r.next("Release:LT")
}

func TestRepeatTimings(t *testing.T) {
	r := plugged(t, 1)
	r.set(0, buttons(padDown|padA))
	r.next("Press:Down Press:A")
	r.after(repeatDelay-time.Millisecond, "")
	r.after(time.Millisecond, "Repeat:Down") // A does not repeat
	r.after(repeatInterval-time.Millisecond, "")
	r.after(time.Millisecond, "Repeat:Down")
	r.after(repeatInterval, "Repeat:Down")
	r.after(time.Second, "Repeat:Down") // once only after a stall
	r.after(repeatInterval-time.Millisecond, "")
	r.after(time.Millisecond, "Repeat:Down")
	r.set(0, state{})
	r.next("Release:Down Release:A")
	r.after(time.Second, "")
	// A new press waits the whole delay again.
	r.set(0, buttons(padDown))
	r.next("Press:Down")
	r.after(repeatDelay-time.Millisecond, "")
	r.after(time.Millisecond, "Repeat:Down")
}

func TestRightStick(t *testing.T) {
	r := plugged(t, 1)
	r.set(0, state{rightY: -32768})
	r.next("Press:ScrollDown")
	r.after(scrollDelay-time.Millisecond, "")
	r.after(time.Millisecond, "Repeat:ScrollDown")
	r.after(scrollInterval, "Repeat:ScrollDown")
	r.set(0, state{rightX: 32767})
	r.next("Release:ScrollDown Press:ScrollRight")
	// Both sticks at once are two different things.
	r.set(0, state{leftY: 32767, rightX: 32767})
	r.next("Press:Up")
	r.m.suspend()
	r.next("")
	r.set(0, state{rightY: 32767})
	r.next("") // it turned without coming to rest
	r.set(0, state{})
	r.next("")
	r.set(0, state{rightY: 32767})
	r.next("Press:ScrollUp")
}

func TestTriggersRepeat(t *testing.T) {
	r := plugged(t, 1)
	r.set(0, state{rightTrigger: 255})
	r.next("Press:RT")
	r.after(repeatDelay, "Repeat:RT")
	r.after(pageInterval-time.Millisecond, "")
	r.after(time.Millisecond, "Repeat:RT")
}

func TestDisconnectWhileHeld(t *testing.T) {
	r := plugged(t, 1)
	r.set(0, buttons(padLeft|padB))
	r.next("Press:Left Press:B")
	r.pads[0] = nil
	r.next("Disconnected:0 Release:Left Release:B")
	r.after(time.Second, "")
}

func TestHeldWhenConnecting(t *testing.T) {
	r := newRig(t)
	r.pads[0] = &state{buttons: padA}
	r.after(0, "Connected:1")
	r.next("")
	r.set(0, state{})
	r.next("")
	r.set(0, buttons(padA))
	r.next("Press:A")
}

func TestTwoControllers(t *testing.T) {
	r := plugged(t, 2)
	r.set(0, buttons(padA))
	r.next("Press:A")
	r.set(1, buttons(padA))
	r.next("") // already held
	r.set(0, state{})
	r.next("")
	r.set(1, state{})
	r.next("Release:A")
	r.set(0, buttons(padA))
	r.set(1, buttons(padB))
	r.next("Press:A Press:B")
	r.pads[1] = nil
	r.next("Disconnected:1 Release:B")
	r.pads[1] = &state{}
	r.after(probeInterval, "Connected:2")
}

func TestEmptySlotsProbedRarely(t *testing.T) {
	r := newRig(t)
	r.after(0, "")
	if got := r.m.wait(r.now); got != probeInterval {
		t.Errorf("with nothing connected, waits %v", got)
	}
	r.reads = 0
	r.after(probeInterval-time.Millisecond, "")
	if r.reads != 0 {
		t.Errorf("%d reads before the next look", r.reads)
	}
	r.pads[2] = &state{}
	r.after(time.Millisecond, "Connected:1")
	if r.reads != slots {
		t.Errorf("%d reads, want %d", r.reads, slots)
	}
	r.reads = 0
	r.next("")
	if r.reads != 1 || r.m.wait(r.now) != pollInterval {
		t.Errorf("%d reads and %v between them", r.reads, r.m.wait(r.now))
	}
}

func TestResumeWhileHeld(t *testing.T) {
	r := plugged(t, 1)
	r.set(0, state{buttons: padA, rightTrigger: 255})
	r.next("Press:A Press:RT")
	if got := text(r.m.suspend()); got != "Release:A Release:RT" {
		t.Errorf("pause: %q", got)
	}
	r.after(time.Second, "")
	r.set(0, state{buttons: padA | padB, rightTrigger: triggerRelease + 1})
	r.next("Press:B") // pressed after the resume
	r.set(0, buttons(padB))
	r.next("")
	r.set(0, state{buttons: padA | padB, rightTrigger: 255})
	r.next("Press:A Press:RT")
}

func TestResumeWithDiagonalAndStick(t *testing.T) {
	r := plugged(t, 1)
	r.set(0, state{buttons: padUp | padRight, leftX: -32767})
	r.next("Press:Up")
	r.m.suspend()
	r.next("")
	r.set(0, state{buttons: padRight, leftX: -32767})
	r.next("") // Right was held too
	r.set(0, stick(0, -32767))
	r.next("") // the stick turned without coming to rest
	r.after(time.Second, "")
	r.set(0, state{})
	r.next("")
	r.set(0, stick(0, -32767))
	r.next("Press:Down")
}

func TestPauseLooksAgain(t *testing.T) {
	r := plugged(t, 1)
	r.m.suspend()
	r.pads[0] = nil
	r.pads[1] = &state{}
	r.next("Disconnected:0 Connected:1")
}

// The watcher is checked with real goroutines, but without waiting for any
// duration: each step ends on an event.
func TestWatcher(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pressed := make(chan state, 1)
	current := state{}
	events := make(chan Event, 16)
	w := watch(ctx, func(slot int) (state, bool) {
		select {
		case current = <-pressed:
		default:
		}
		return current, slot == 0
	}, func(e Event) { events <- e })
	expect := func(want ...Event) {
		t.Helper()
		var got []Event
		for range want {
			select {
			case e := <-events:
				got = append(got, e)
			case <-time.After(10 * time.Second):
				t.Fatalf("got %q, want %q", text(got), text(want))
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("got %q, want %q", text(got), text(want))
		}
	}
	expect(Event{Connected, None, 1})
	pressed <- state{packet: 1, buttons: padA}
	expect(Event{Press, A, 1})
	w.Pause()
	w.Pause()
	expect(Event{Release, A, 1})
	w.Resume()
	w.Resume()
	cancel()
	w.Wait()
	if len(events) != 0 {
		t.Errorf("%d events too many", len(events))
	}
}
