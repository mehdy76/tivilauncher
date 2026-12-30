package main

import (
	"testing"

	"tivilauncher/internal/cast"
)

func TestTrouble(t *testing.T) {
	const listening, pending, connected, supported int32 = 1, 2, 3, 3
	for _, c := range []struct {
		listening, wifi int32
		want            string
	}{
		{listening, supported, ""},
		{pending, supported, ""},
		{connected, supported, ""},
		{listeningNo, supported, cast.ReasonWiFi},
		{listeningNo, wifiNotSupported, cast.ReasonUnsupported},
		{listeningPolicy, supported, cast.ReasonPolicy},
		{listeningUnavailable, supported, cast.ReasonBusy},
	} {
		if got := troubleOf(c.listening, c.wifi); got != c.want {
			t.Errorf("listening %d, Wi-Fi %d: %q, want %q", c.listening, c.wifi, got, c.want)
		}
	}
}
