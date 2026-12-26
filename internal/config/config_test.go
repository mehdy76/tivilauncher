package config

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"tivilauncher/internal/remote"
)

func TestDefaultJSONRoundTrips(t *testing.T) {
	got, err := Parse(DefaultJSON())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, Default()) {
		t.Fatalf("got %+v, want %+v", got, Default())
	}
}

func TestPartialFileKeepsDefaults(t *testing.T) {
	got, err := Parse([]byte("\xEF\xBB\xBF" + `{"version":1,"repeat_interval_ms":120,"mapping":{"back":"backspace","home":"none"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got.Remote.RepeatInterval != 120*time.Millisecond || got.Remote.RepeatDelay != 400*time.Millisecond {
		t.Errorf("timings = %+v", got.Remote)
	}
	if got.Remote.Mapping[remote.ButtonBack] != remote.KeyBackspace || got.Remote.Mapping[remote.ButtonOK] != remote.KeyEnter {
		t.Errorf("mapping = %v", got.Remote.Mapping)
	}
	if _, mapped := got.Remote.Mapping[remote.ButtonHome]; mapped {
		t.Error("home is still mapped")
	}
	if _, mapped := Default().Remote.Mapping[remote.ButtonHome]; !mapped {
		t.Error("parsing changed the defaults")
	}
}

func TestRejected(t *testing.T) {
	for name, c := range map[string]struct{ json, want string }{
		"empty":          {``, "EOF"},
		"no version":     {`{}`, "version is 0"},
		"future version": {`{"version":2}`, "version is 2"},
		"typo":           {`{"version":1,"repeat_ms":3}`, "unknown field"},
		"trailing data":  {`{"version":1} {}`, "after the JSON"},
		"handle":         {`{"version":1,"handle":"0x12345"}`, "handle"},
		"button":         {`{"version":1,"mapping":{"okay":"enter"}}`, `unknown button "okay"`},
		"key":            {`{"version":1,"mapping":{"ok":"return"}}`, `unknown key "return"`},
		"range":          {`{"version":1,"flush_interval_ms":0}`, "flush_interval_ms: 0 is outside"},
	} {
		if _, err := Parse([]byte(c.json)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to mention %q", name, err, c.want)
		}
	}
}
