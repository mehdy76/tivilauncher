package main

import (
	"strings"
	"testing"
	"time"

	"tivilauncher/internal/remote"
)

func TestPercentile(t *testing.T) {
	var sorted []time.Duration
	for i := 1; i <= 50; i++ {
		sorted = append(sorted, time.Duration(i))
	}
	for p, want := range map[int]time.Duration{0: 1, 50: 25, 95: 48, 100: 50} {
		if got := percentile(sorted, p); got != want {
			t.Errorf("p%d = %d, want %d", p, got, want)
		}
	}
	if got := percentile(sorted[:1], 95); got != 1 {
		t.Errorf("single value p95 = %d", got)
	}
}

func TestDiagnosisReport(t *testing.T) {
	d := newDiagnosis()
	d.press(remote.ButtonOK, 150*time.Millisecond, true)
	d.press(remote.ButtonMic, time.Hour, false)
	var out strings.Builder
	if err := d.write(&out, remote.Stats{GhostsSuppressed: 2}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"presses            2", "ghosts suppressed  2", "latency (1 keys)", "ABOVE TARGET"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "not seen   ok") {
		t.Error("ok reported as missing")
	}
}
