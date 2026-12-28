package main

import (
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"
)

func TestParseStat(t *testing.T) {
	for line, want := range map[string]process{
		"12 (sh) S 1 12 12 0":          {12, 1, false},
		"13 (a) Z (b) R 12 13":         {13, 12, false},
		"14 (gone) Z 12 14 14 0 -1 42": {14, 12, true},
	} {
		if got, ok := parseStat(line); !ok || got != want {
			t.Errorf("%q gave %+v, %v", line, got, ok)
		}
	}
	for _, line := range []string{"", "x", "12 (sh)"} {
		if _, ok := parseStat(line); ok {
			t.Errorf("%q was read", line)
		}
	}
}

func TestDescendants(t *testing.T) {
	all := []process{{2, 1, false}, {3, 2, true}, {4, 3, false}, {5, 9, false}, {1, 0, false}}
	if got := descendants(all, 1); !slices.Equal(got, []int{2, 4}) {
		t.Errorf("%v", got)
	}
}

// A program that leaves another one behind takes it along at the end.
func TestEnd(t *testing.T) {
	f := &family{log: slog.New(slog.DiscardHandler), renew: make(chan struct{}, 1), mine: make(map[int]bool)}
	pidFile := filepath.Join(t.TempDir(), "pid")
	cmd := exec.Command("/bin/sh", "-c", `sleep 60 & echo $! > "$0"; wait`, pidFile)
	if err := f.start(cmd); err != nil {
		t.Fatal(err)
	}
	go func() { _, _ = f.wait(cmd) }()
	for deadline := time.Now().Add(5 * time.Second); len(descendants(processes(), os.Getpid())) < 2; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("not started")
		}
	}
	f.end()
	if left := descendants(processes(), os.Getpid()); len(left) > 0 {
		t.Errorf("%v still run", left)
		_ = syscall.Kill(left[0], syscall.SIGKILL)
	}
	if err := f.start(exec.Command("/bin/true")); err == nil {
		t.Error("a program started after the end")
	}
}

func TestExitCodes(t *testing.T) {
	f := &family{log: slog.New(slog.DiscardHandler), renew: make(chan struct{}, 1), mine: make(map[int]bool)}
	path := filepath.Join(t.TempDir(), "launcher")
	for script, want := range map[string]int{"exit 10": 10, "exit 0": 0, "kill -9 $$": -1} {
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		if code, err := f.launch(path); code != want || err != nil {
			t.Errorf("%q gave %d, %v", script, code, err)
		}
	}
	if _, err := f.launch(path + "x"); err == nil {
		t.Error("a missing program started")
	}
}
