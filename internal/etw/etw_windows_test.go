package etw

import (
	"errors"
	"testing"
	"time"
	"unsafe"
)

func TestLayouts(t *testing.T) {
	var p eventTraceProperties
	var l eventTraceLogfile
	var r eventRecord
	for _, c := range []struct {
		name      string
		got, want uintptr
	}{
		{"EVENT_TRACE_PROPERTIES", unsafe.Sizeof(p), 120},
		{"ClientContext", unsafe.Offsetof(p.Wnode.ClientContext), 40},
		{"Wnode.Flags", unsafe.Offsetof(p.Wnode.Flags), 44},
		{"BufferSize", unsafe.Offsetof(p.BufferSize), 48},
		{"MinimumBuffers", unsafe.Offsetof(p.MinimumBuffers), 52},
		{"MaximumBuffers", unsafe.Offsetof(p.MaximumBuffers), 56},
		{"LogFileMode", unsafe.Offsetof(p.LogFileMode), 64},
		{"FlushTimer", unsafe.Offsetof(p.FlushTimer), 68},
		{"LoggerNameOffset", unsafe.Offsetof(p.LoggerNameOffset), 116},
		{"EVENT_TRACE_LOGFILEW", unsafe.Sizeof(l), 448},
		{"LoggerName", unsafe.Offsetof(l.LoggerName), 8},
		{"ProcessTraceMode", unsafe.Offsetof(l.ProcessTraceMode), 28},
		{"EventRecordCallback", unsafe.Offsetof(l.EventRecordCallback), 424},
		{"Context", unsafe.Offsetof(l.Context), 440},
		{"EVENT_RECORD", unsafe.Sizeof(r), 112},
		{"TimeStamp", unsafe.Offsetof(r.TimeStamp), 16},
		{"ProviderId", unsafe.Offsetof(r.ProviderID), 24},
		{"UserDataLength", unsafe.Offsetof(r.UserDataLength), 86},
		{"UserData", unsafe.Offsetof(r.UserData), 96},
		{"UserContext", unsafe.Offsetof(r.UserContext), 104},
	} {
		if c.got != c.want {
			t.Errorf("%s = %d, want %d", c.name, c.got, c.want)
		}
	}
}

func TestProviderGUID(t *testing.T) {
	if got, want := BthPort.String(), "{8A1F9517-3A8C-4A9E-A018-4F17A200F277}"; got != want {
		t.Fatalf("BthPort = %s, want %s", got, want)
	}
}

// Needs elevation or membership of the Performance Log Users group.
func TestStartAndStop(t *testing.T) {
	start := func() *Session {
		s, err := Start("TiviLauncherBridgeTest", BthPort, 15*time.Millisecond, func([]byte, time.Duration) {})
		if errors.Is(err, ErrAccessDenied) {
			t.Skip("this account may not start ETW sessions")
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	orphan := start()
	s := start() // takes over from the first one, as after a crash
	if err := s.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
	// Only now: its reader, if slow to connect by name, was given the new session.
	// After a real crash, it is gone with its process.
	select {
	case <-orphan.Done():
	case <-time.After(5 * time.Second):
		t.Error("the orphan session is still running")
	}
}

func TestCheckSettings(t *testing.T) {
	for _, c := range []struct {
		name   string
		values map[string]uint64
		ok     bool
	}{
		{"configured", map[string]uint64{"EtwLogSensitiveData": 1, "MaxEtwBytes": 0x400}, true},
		{"default Windows", nil, false},
		{"masked", map[string]uint64{"EtwLogSensitiveData": 0, "MaxEtwBytes": 0x400}, false},
		{"truncated", map[string]uint64{"EtwLogSensitiveData": 1, "MaxEtwBytes": 16}, false},
		{"size missing", map[string]uint64{"EtwLogSensitiveData": 1}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := checkSettings(func(name string) (uint64, bool, error) {
				v, found := c.values[name]
				return v, found, nil
			})
			if (err == nil) != c.ok {
				t.Fatalf("err = %v, want ok = %v", err, c.ok)
			}
		})
	}
}
