package voice

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"tivilauncher/internal/pulse"
	"tivilauncher/internal/pulse/pulsetest"
)

func TestMicrophone(t *testing.T) {
	// The default source is what the TV plays: the other one must be taken.
	s := &pulsetest.Server{
		Sources: []pulsetest.Sink{
			{Index: 1, Name: "tv.monitor", Volumes: []uint32{pulse.Norm}, Monitor: 0},
			{Index: 2, Name: "mic", Volumes: []uint32{pulse.Norm}, Monitor: pulse.Invalid},
		},
		Record: [][]byte{{1, 0, 2}, {0, 0xFF, 0xFF}}, // a sample cut in two
	}
	pulsetest.Start(t, s)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var got []int16
	opened := false
	err := pcMicrophone{}.Record(ctx, func(samples []int16) {
		opened = true
		if got = append(got, samples...); len(got) >= 3 {
			cancel()
		}
	})
	if err != nil || !opened || !slices.Equal(got, []int16{1, 2, -1}) {
		t.Errorf("%v, opened %v, %v", got, opened, err)
	}
}

func TestNoMicrophone(t *testing.T) {
	pulsetest.Start(t, &pulsetest.Server{Sources: []pulsetest.Sink{{Index: 1, Name: "tv.monitor", Monitor: 0}}})
	record := func() error { return pcMicrophone{}.Record(t.Context(), func([]int16) { t.Error("sound") }) }
	if err := record(); CodeOf(err) != NoMicrophone {
		t.Errorf("only what the TV plays: %v", err)
	}
	t.Setenv("PULSE_SERVER", "unix:"+t.TempDir()+"/nothing")
	if err := record(); CodeOf(err) != NoMicrophone {
		t.Errorf("no sound server: %v", err)
	}
}

// False programs, scripts that stand for whisper-cli.
func TestWhisperProgram(t *testing.T) {
	dir := t.TempDir()
	write := func(script string) {
		if err := os.WriteFile(filepath.Join(dir, cliName), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	w := whisper{dir: dir, path: "ggml-x.bin"}
	if w.available() {
		t.Error("available without a program")
	}
	write(`cat >/dev/null; echo "Ouvre YouTube. $LD_LIBRARY_PATH"`)
	t.Setenv("LD_LIBRARY_PATH", "/opt/lib")
	text, err := w.transcribe(t.Context(), nil, "fr", "")
	if want := "Ouvre YouTube. " + dir + ":/opt/lib\n"; err != nil || text != want || !w.available() {
		t.Errorf("%q, %v", text, err)
	}
	write("exit 127")
	if _, err := w.transcribe(t.Context(), nil, "fr", ""); CodeOf(err) != NotInstalled {
		t.Errorf("a missing library: %v", err)
	}
}
