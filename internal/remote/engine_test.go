package remote

import (
	"slices"
	"testing"
	"time"
)

func ms(n int) time.Duration { return time.Duration(n) * time.Millisecond }

type op int

const (
	opReport op = iota
	opGhost
	opTick
	opReleaseAll
)

// step is one engine call; "at" differs from "now" for events delivered late.
type step struct {
	op      op
	now, at int
	button  Button
	handle  uint16
	ghost   GhostKey
	want    []Action
}

func rep(now, at int, b Button, want ...Action) step {
	return step{op: opReport, now: now, at: at, button: b, handle: 0x0030, want: want}
}

func gd(now, at int, k Key, want ...Action) step {
	return step{op: opGhost, now: now, at: at, ghost: GhostKey{k, true}, want: want}
}

func gu(now, at int, k Key, want ...Action) step {
	return step{op: opGhost, now: now, at: at, ghost: GhostKey{k, false}, want: want}
}

func tick(now int, want ...Action) step { return step{op: opTick, now: now, want: want} }

func releaseAll(want ...Action) step { return step{op: opReleaseAll, want: want} }

func down(b Button, k Key) Action   { return Action{Button: b, Key: k, Down: true} }
func up(b Button, k Key) Action     { return Action{Button: b, Key: k} }
func repeat(b Button, k Key) Action { return Action{Button: b, Key: k, Down: true, Repeat: true} }
func kdown(k Key) Action            { return down(ButtonNone, k) }
func kup(k Key) Action              { return up(ButtonNone, k) }
func krepeat(k Key) Action          { return repeat(ButtonNone, k) }

func run(t *testing.T, e *Engine, steps []step) {
	t.Helper()
	for i, s := range steps {
		var got []Action
		switch s.op {
		case opReport:
			got = e.HandleReport(Report{Handle: s.handle, Button: s.button}, ms(s.at), ms(s.now))
		case opGhost:
			got = e.HandleGhost(s.ghost, ms(s.at), ms(s.now))
		case opTick:
			got = e.Tick(ms(s.now))
		case opReleaseAll:
			got = e.ReleaseAll()
		}
		if !slices.Equal(got, s.want) {
			t.Fatalf("step %d (now=%d): got %+v, want %+v", i, s.now, got, s.want)
		}
	}
}

func TestEngineFixture(t *testing.T) {
	f := loadFixture(t)
	mapping := DefaultConfig().Mapping
	for _, fb := range f.Buttons {
		t.Run(fb.Name, func(t *testing.T) {
			e := NewEngine(DefaultConfig())
			key, mapped := mapping[fb.button]
			if !mapped {
				t.Fatal("not mapped")
			}
			send := func(report string, at int) []Action {
				r, ok := ParseNotification(frame(t, f.Handle, report))
				if !ok {
					t.Fatal("not parsed")
				}
				return e.HandleReport(r, ms(at), ms(at))
			}
			wantDown := []Action{down(fb.button, key)}
			wantUp := []Action{up(fb.button, key)}
			if got := send(fb.Press, 1000); !slices.Equal(got, wantDown) {
				t.Fatalf("press: %+v", got)
			}
			if fb.WrongKey != nil {
				run(t, e, []step{gd(1005, 1005, fb.WrongKey.VK)})
			}
			if got := send(fb.Release, 1100); !slices.Equal(got, wantUp) {
				t.Fatalf("release: %+v", got)
			}
			suppressed := 0
			if fb.WrongKey != nil {
				run(t, e, []step{gu(1105, 1105, fb.WrongKey.VK), tick(2000)})
				suppressed = 1
			}
			if got := e.Stats(); got != (Stats{GhostsSuppressed: suppressed}) {
				t.Errorf("stats %+v", got)
			}
		})
	}
}

func TestEngine(t *testing.T) {
	okDown, okUp := down(ButtonOK, KeyEnter), up(ButtonOK, KeyEnter)
	upDown, upUp := down(ButtonUp, KeyUp), up(ButtonUp, KeyUp)
	upRepeat := repeat(ButtonUp, KeyUp)

	cases := []struct {
		name  string
		steps []step
		stats Stats
	}{
		{name: "repeat timing", steps: []step{
			rep(1000, 1000, ButtonUp, upDown),
			tick(1399),
			tick(1400, upRepeat),
			tick(1489),
			tick(1490, upRepeat),
			rep(1500, 1500, ButtonNone, upUp),
			tick(2000),
		}},
		{name: "volume repeats", steps: []step{
			rep(0, 0, ButtonVolumeDown, down(ButtonVolumeDown, KeyVolumeDown)),
			tick(400, repeat(ButtonVolumeDown, KeyVolumeDown)),
		}},
		{name: "no repeat for ok", steps: []step{
			rep(0, 0, ButtonOK, okDown),
			tick(5000),
			rep(5000, 5000, ButtonNone, okUp),
		}},
		{name: "late tick gives one repeat", steps: []step{
			rep(0, 0, ButtonUp, upDown),
			tick(1000, upRepeat),
			tick(1089),
			tick(1090, upRepeat),
		}},
		{name: "repeat counted from delivery", steps: []step{
			rep(1000, 100, ButtonUp, upDown),
			tick(1399),
			tick(1400, upRepeat),
		}},
		{name: "handle call runs due work first", steps: []step{
			rep(0, 0, ButtonUp, upDown),
			rep(500, 500, ButtonNone, upRepeat, upUp),
		}},
		{name: "press releases previous, duplicates and strays ignored", steps: []step{
			rep(0, 0, ButtonNone),
			rep(10, 10, ButtonOK, okDown),
			rep(20, 20, ButtonOK),
			rep(30, 30, ButtonUp, okUp, upDown),
			rep(40, 40, ButtonNone, upUp),
			rep(50, 50, ButtonNone),
		}},
		{name: "wrong handle ignored", steps: []step{
			{op: opReport, now: 0, at: 0, handle: 0x0031, button: ButtonOK},
			rep(1, 1, ButtonOK, okDown),
			{op: opReport, now: 2, at: 2, handle: 0x0031, button: ButtonNone},
		}},
		{name: "lost release, late release", stats: Stats{ForcedReleases: 1}, steps: []step{
			rep(0, 0, ButtonUp, upDown),
			tick(14900, upRepeat),
			tick(15000, upUp),
			tick(16000),
			rep(16000, 16000, ButtonNone),
			rep(17000, 17000, ButtonUp, upDown),
			rep(17001, 17001, ButtonNone, upUp),
		}},
		{name: "lost release of the mic", stats: Stats{ForcedReleases: 1}, steps: []step{
			rep(0, 0, ButtonMic, down(ButtonMic, KeyF21)),
			tick(15000, up(ButtonMic, KeyF21)),
		}},

		{name: "ghost after trace", stats: Stats{GhostsSuppressed: 1}, steps: []step{
			rep(1000, 1000, ButtonOK, okDown),
			gd(1005, 1005, KeyRight),
			gu(1090, 1090, KeyRight),
			rep(1095, 1095, ButtonNone, okUp),
			tick(3000),
		}},
		{name: "ghost before trace", stats: Stats{GhostsSuppressed: 1}, steps: []step{
			gd(1000, 1000, KeyRight),
			gu(1090, 1090, KeyRight),
			rep(1200, 995, ButtonOK, okDown),
			rep(1200, 1095, ButtonNone, okUp),
			tick(3000),
		}},
		{name: "ghost still down when trace arrives", stats: Stats{GhostsSuppressed: 2}, steps: []step{
			gd(1000, 1000, KeyF22),
			rep(1010, 1000, ButtonHome, down(ButtonHome, KeyF24)),
			gd(1020, 1020, KeyF22),
			gu(1030, 1030, KeyF22),
			tick(3000),
		}},
		{name: "short press reported before ghost", stats: Stats{GhostsSuppressed: 1}, steps: []step{
			rep(1200, 1000, ButtonOK, okDown),
			rep(1200, 1002, ButtonNone, okUp),
			gd(1201, 1001, KeyRight),
			gu(1202, 1080, KeyRight),
			tick(3000),
		}},
		{name: "older press still in history", stats: Stats{GhostsSuppressed: 1}, steps: []step{
			rep(1000, 1000, ButtonOK, okDown),
			rep(1000, 1010, ButtonNone, okUp),
			rep(1200, 1200, ButtonOK, okDown),
			rep(1200, 1210, ButtonNone, okUp),
			gd(1220, 1005, KeyRight),
		}},
		{name: "just inside before press", stats: Stats{GhostsSuppressed: 1}, steps: []step{
			gd(920, 920, KeyRight),
			rep(930, 1000, ButtonOK, okDown),
			gu(940, 940, KeyRight),
			tick(3000),
		}},
		{name: "just outside before press", stats: Stats{KeysReplayed: 1}, steps: []step{
			gd(919, 919, KeyRight),
			rep(930, 1000, ButtonOK, okDown),
			gu(940, 940, KeyRight),
			tick(1219, kdown(KeyRight), kup(KeyRight)),
		}},
		{name: "just inside after release", stats: Stats{GhostsSuppressed: 1}, steps: []step{
			rep(1000, 1000, ButtonOK, okDown),
			rep(1100, 1100, ButtonNone, okUp),
			gd(1180, 1180, KeyRight),
			gu(1190, 1190, KeyRight),
			tick(3000),
		}},
		{name: "just outside after release", stats: Stats{KeysReplayed: 1}, steps: []step{
			rep(1000, 1000, ButtonOK, okDown),
			rep(1100, 1100, ButtonNone, okUp),
			gd(1181, 1181, KeyRight),
			gu(1190, 1190, KeyRight),
			tick(1481, kdown(KeyRight), kup(KeyRight)),
		}},
		{name: "other button does not explain a ghost", stats: Stats{KeysReplayed: 1}, steps: []step{
			rep(1000, 1000, ButtonOK, okDown),
			gd(1000, 1000, KeyApps),
			tick(1300, kdown(KeyApps)),
		}},
		{name: "mic ghost", stats: Stats{GhostsSuppressed: 1}, steps: []step{
			rep(1000, 1000, ButtonMic, down(ButtonMic, KeyF21)),
			gd(1010, 1010, KeyApps),
			gu(1190, 1190, KeyApps),
			rep(1200, 1200, ButtonNone, up(ButtonMic, KeyF21)),
		}},
		{name: "report too late", stats: Stats{KeysReplayed: 1}, steps: []step{
			gd(1000, 1000, KeyRight),
			rep(1300, 1000, ButtonOK, kdown(KeyRight), okDown),
			gu(1310, 1310, KeyRight, kup(KeyRight)),
		}},
		{name: "ghost handled after its deadline", stats: Stats{KeysReplayed: 1}, steps: []step{
			gd(1300, 1000, KeyRight, kdown(KeyRight)),
			gu(1300, 1001, KeyRight, kup(KeyRight)),
		}},

		{name: "physical key with up queued", stats: Stats{KeysReplayed: 1}, steps: []step{
			gd(1000, 1000, KeyRight),
			gu(1050, 1050, KeyRight),
			tick(1299),
			tick(1300, kdown(KeyRight), kup(KeyRight)),
		}},
		{name: "physical key held with auto-repeat", stats: Stats{KeysReplayed: 3}, steps: []step{
			gd(1000, 1000, KeyRight),
			gd(1250, 1250, KeyRight),
			tick(1300, kdown(KeyRight), krepeat(KeyRight)),
			gd(1350, 1350, KeyRight, krepeat(KeyRight)),
			gu(1400, 1400, KeyRight, kup(KeyRight)),
			gd(1500, 1500, KeyRight),
		}},
		{name: "physical order", stats: Stats{KeysReplayed: 3}, steps: []step{
			gd(1000, 1000, KeyRight),
			gu(1010, 1010, KeyRight),
			gd(1020, 1020, KeyApps),
			gu(1030, 1030, KeyApps),
			gd(1040, 1040, KeyRight),
			gu(1050, 1050, KeyRight),
			tick(2000, kdown(KeyRight), kup(KeyRight), kdown(KeyApps), kup(KeyApps), kdown(KeyRight), kup(KeyRight)),
		}},
		{name: "ghost after pending physical key", stats: Stats{KeysReplayed: 1, GhostsSuppressed: 1}, steps: []step{
			gd(1000, 1000, KeyRight),
			gu(1010, 1010, KeyRight),
			gd(1200, 1200, KeyRight),
			rep(1210, 1200, ButtonOK, okDown),
			gu(1220, 1220, KeyRight),
			tick(1300, kdown(KeyRight), kup(KeyRight)),
		}},
		{name: "orphan up passes", steps: []step{
			gu(0, 0, KeyF22, kup(KeyF22)),
		}},
		{name: "unrelated key passes", stats: Stats{KeysReplayed: 1}, steps: []step{
			gd(0, 0, KeyEnter, kdown(KeyEnter)),
			gu(1, 1, KeyEnter, kup(KeyEnter)),
		}},
		{name: "full queue replays the oldest", stats: Stats{KeysReplayed: 1}, steps: func() []step {
			var s []step
			for i := range maxPending {
				s = append(s, gd(i, i, KeyRight), gu(i, i, KeyRight))
			}
			return append(s, gd(20, 20, KeyRight, kdown(KeyRight), kup(KeyRight)))
		}()},

		{name: "release all idle", steps: []step{releaseAll()}},
		{name: "release all held button", steps: []step{
			rep(0, 0, ButtonUp, upDown),
			releaseAll(upUp),
			tick(20000),
			releaseAll(),
		}},
		{name: "release all mic", steps: []step{
			rep(0, 0, ButtonMic, down(ButtonMic, KeyF21)),
			releaseAll(up(ButtonMic, KeyF21)),
		}},
		{name: "release all pending keys", stats: Stats{KeysReplayed: 2}, steps: []step{
			gd(0, 0, KeyApps),
			gd(1, 1, KeyRight),
			gu(2, 2, KeyRight),
			releaseAll(kdown(KeyApps), kdown(KeyRight), kup(KeyRight), kup(KeyApps)),
			releaseAll(),
		}},
		{name: "release all replayed key still held", stats: Stats{KeysReplayed: 1}, steps: []step{
			gd(0, 0, KeyRight),
			tick(300, kdown(KeyRight)),
			releaseAll(kup(KeyRight)),
			releaseAll(),
		}},
		{name: "release all suppressed key", stats: Stats{GhostsSuppressed: 1}, steps: []step{
			rep(0, 0, ButtonOK, okDown),
			gd(1, 1, KeyRight),
			releaseAll(okUp),
			gu(2, 2, KeyRight, kup(KeyRight)),
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := NewEngine(DefaultConfig())
			run(t, e, c.steps)
			if got := e.Stats(); got != c.stats {
				t.Errorf("stats %+v, want %+v", got, c.stats)
			}
		})
	}
}

func TestNextDeadline(t *testing.T) {
	e := NewEngine(DefaultConfig())
	check := func(want int) {
		t.Helper()
		got, ok := e.NextDeadline()
		if want < 0 {
			if ok {
				t.Fatalf("unexpected deadline %v", got)
			}
			return
		}
		if !ok || got != ms(want) {
			t.Fatalf("deadline %v %v, want %v", got, ok, ms(want))
		}
	}
	check(-1)
	e.HandleGhost(GhostKey{KeyRight, true}, ms(100), ms(120))
	check(400)
	e.HandleReport(Report{0x30, ButtonUp}, ms(150), ms(160))
	check(400)
	e.Tick(ms(400))
	check(560)
	e.Tick(ms(560))
	check(650)
	e.HandleReport(Report{0x30, ButtonNone}, ms(600), ms(600))
	check(-1)
	e.HandleReport(Report{0x30, ButtonOK}, ms(1000), ms(1000))
	check(16000)
	e.ReleaseAll()
	check(-1)
}

func TestConfig(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Handle, cfg.RepeatInterval, cfg.MaxHold = 0, 0, 0
	e := NewEngine(cfg)
	cfg.Mapping[ButtonUp] = KeyEnter // the engine must keep its own copy
	run(t, e, []step{
		{op: opReport, handle: 0x1234, button: ButtonUp, want: []Action{down(ButtonUp, KeyUp)}},
		tick(1_000_000),
	})
	if d, ok := e.NextDeadline(); ok {
		t.Errorf("unexpected deadline %v", d)
	}
}
