package main

import (
	"testing"
	"time"
)

func TestHookWatch(t *testing.T) {
	var w hookWatch
	if _, armed := w.deadline(); armed || w.lost(time.Hour, 0) {
		t.Error("an idle watch reported something")
	}
	w.expect(10, 3)
	w.expect(20, 3) // a second press must not postpone the check
	if w.lost(9, 3) {
		t.Error("reported before the deadline")
	}
	if !w.lost(10, 3) {
		t.Error("missing ghost not reported")
	}
	if w.lost(11, 3) {
		t.Error("reported twice")
	}
	w.expect(30, 3)
	if w.lost(30, 4) {
		t.Error("reported although a ghost was suppressed")
	}
}
