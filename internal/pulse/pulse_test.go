package pulse_test

import (
	"bytes"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"tivilauncher/internal/pulse"
	"tivilauncher/internal/pulse/pulsetest"
)

func dial(t *testing.T) *pulse.Client {
	t.Helper()
	c, err := pulse.Dial("test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

func TestDescriptions(t *testing.T) {
	s := &pulsetest.Server{
		Sinks:   []pulsetest.Sink{{Index: 1, Name: "hdmi", Volumes: []uint32{100, 200}, Muted: true, Monitor: 3}},
		Sources: []pulsetest.Sink{{Index: 3, Name: "hdmi.monitor", Volumes: []uint32{1}, Monitor: 1}, {Index: 4, Name: "mic", Volumes: []uint32{1}, Monitor: pulse.Invalid}},
		Inputs:  []pulsetest.Input{{Index: 9, Client: 2, Sink: 1, Corked: true, PID: "42"}},
		Clients: map[uint32]string{2: "43"},
	}
	pulsetest.Start(t, s)
	c := dial(t)
	sink, err := c.Sink(pulse.DefaultSink)
	if err != nil || sink.Index != 1 || !sink.Muted || sink.Monitor != 3 || !slices.Equal(sink.Volumes, []uint32{100, 200}) {
		t.Errorf("%+v, %v", sink, err)
	}
	sources, err := c.Sources()
	if err != nil || len(sources) != 2 || sources[1].Name != "mic" || sources[1].Monitor != pulse.Invalid {
		t.Errorf("%+v, %v", sources, err)
	}
	inputs, err := c.SinkInputs()
	if err != nil || len(inputs) != 1 || !inputs[0].Corked || inputs[0].Properties["application.process.id"] != "42" {
		t.Errorf("%+v, %v", inputs, err)
	}
	clients, err := c.Clients()
	if err != nil || clients[2]["application.process.id"] != "43" {
		t.Errorf("%v, %v", clients, err)
	}
	if _, err := c.Sink("gone"); !errors.Is(err, pulse.NoEntity) {
		t.Errorf("an output that is not there: %v", err)
	}
}

func TestPlay(t *testing.T) {
	s := &pulsetest.Server{}
	pulsetest.Start(t, s)
	p, err := dial(t).Play(24000, 36000)
	if err != nil {
		t.Fatal(err)
	}
	sound := bytes.Repeat([]byte{1, 2, 3, 4}, 30000) // far more than what is asked at once
	if err := p.Write(sound); err != nil {
		t.Fatal(err)
	}
	p.Trigger()
	if err := p.Drain(); err != nil {
		t.Fatal(err)
	}
	p.Close()
	s.Lock()
	defer s.Unlock()
	if !bytes.Equal(s.Played, sound) || !s.Drained {
		t.Errorf("%d bytes played, drained %v", len(s.Played), s.Drained)
	}
}

func TestRecord(t *testing.T) {
	s := &pulsetest.Server{Record: [][]byte{{1, 2}, {3, 4}}}
	pulsetest.Start(t, s)
	c := dial(t)
	r, err := c.Record(pulse.RecordOptions{Source: pulse.Invalid, Format: pulse.S16LE, Rate: 16000, Fragment: 1600, DirectOn: pulse.Invalid})
	if err != nil {
		t.Fatal(err)
	}
	var got []byte
	for len(got) < 4 {
		select {
		case piece := <-r.Pieces():
			got = append(got, piece...)
		case <-time.After(5 * time.Second):
			t.Fatal("no sound")
		}
	}
	if !bytes.Equal(got, []byte{1, 2, 3, 4}) {
		t.Errorf("% x", got)
	}
	c.Close()
	if _, more := <-r.Pieces(); more {
		t.Error("the stream goes on without its server")
	}
	if _, err := c.SinkInputs(); err == nil {
		t.Error("an answer without a connection")
	}
}

func TestNoServer(t *testing.T) {
	t.Setenv("PULSE_SERVER", "unix:"+t.TempDir()+"/nothing")
	if _, err := pulse.Dial("test"); err == nil {
		t.Error("connected to nothing")
	}
}

// Reads the real server, if PULSE_LIVE is set, without changing anything.
func TestLiveRead(t *testing.T) {
	if testing.Short() || !live() {
		t.Skip("set PULSE_LIVE to read the sound server of this PC")
	}
	c := dial(t)
	sink, err := c.Sink(pulse.DefaultSink)
	t.Logf("default sink %+v, %v", sink, err)
	if err != nil {
		t.Fatal(err)
	}
	source, err := c.Source(pulse.DefaultSource)
	t.Logf("default source %+v, %v", source, err)
	sinks, err := c.Sinks()
	t.Logf("%d sinks, %v", len(sinks), err)
	if err != nil {
		t.Error(err)
	}
	sources, err := c.Sources()
	t.Logf("sources %+v, %v", sources, err)
	if err != nil {
		t.Error(err)
	}
	inputs, err := c.SinkInputs()
	t.Logf("%d sink inputs, %v", len(inputs), err)
	if err != nil {
		t.Error(err)
	}
	clients, err := c.Clients()
	t.Logf("%d clients, %v", len(clients), err)
	if err != nil {
		t.Error(err)
	}
}

func live() bool { return os.Getenv("PULSE_LIVE") != "" }
