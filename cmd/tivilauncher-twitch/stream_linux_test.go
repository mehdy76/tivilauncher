package main

import (
	"testing"

	"tivilauncher/internal/webview"
)

func TestTooSmall(t *testing.T) {
	for size, want := range map[[2]int32]bool{
		{538, 302}: false, {640, 360}: false, {1920, 1080}: false,
		{538, 101}: true, // on its way to a corner
		{399, 600}: true,
	} {
		if got := tooSmall(webview.Rect{Left: 10, Top: 10, Right: 10 + size[0], Bottom: 10 + size[1]}); got != want {
			t.Errorf("%v: %v", size, got)
		}
	}
}
