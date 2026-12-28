package update

import (
	"testing"
	"time"
)

func TestRealInput(t *testing.T) {
	now := time.Now()
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	for name, c := range map[string]struct {
		idle           time.Duration
		awakeAt, press time.Time
		want           time.Duration
	}{
		"never kept awake":       {time.Minute, time.Time{}, time.Time{}, time.Minute},
		"no press since":         {time.Second, ago(time.Second), ago(time.Minute), time.Minute},
		"counted a little later": {980 * time.Millisecond, ago(time.Second), ago(time.Minute), time.Minute},
		"a press since":          {time.Second, ago(10 * time.Second), ago(time.Minute), time.Second},
	} {
		if got := realInput(c.idle, now, c.awakeAt, c.press); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestWithoutDisplay(t *testing.T) {
	t.Setenv("DISPLAY", ":987")
	if got := SinceInput(); got != noDisplay {
		t.Errorf("%v", got)
	}
	KeepAwake()
}
