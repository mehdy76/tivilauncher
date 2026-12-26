package qpc

import (
	"testing"
	"time"
)

func TestConvertDoesNotOverflow(t *testing.T) {
	const freq = 10_000_000
	uptime := int64(400 * 24 * 3600)
	got := convert(uptime*freq+5, freq)
	want := time.Duration(uptime)*time.Second + 500*time.Nanosecond
	if got != want {
		t.Fatalf("convert = %v, want %v", got, want)
	}
}

func TestNowAdvances(t *testing.T) {
	start := Now()
	time.Sleep(20 * time.Millisecond)
	if elapsed := Now() - start; elapsed < 10*time.Millisecond || elapsed > 5*time.Second {
		t.Fatalf("elapsed = %v", elapsed)
	}
}
