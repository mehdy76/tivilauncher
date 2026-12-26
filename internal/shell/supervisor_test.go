package shell

import (
	"errors"
	"log/slog"
	"testing"
	"time"
)

type run struct {
	lasts time.Duration
	code  int
	err   error
}

func TestSupervise(t *testing.T) {
	never := func(int) bool { return false }
	tests := map[string]struct {
		runs  []run
		ended func(launches int) bool
	}{
		"desktop requested":                {[]run{{time.Hour, ExitDesktop, nil}}, never},
		"three quick crashes":              {[]run{{0, 1, nil}, {0, 2, nil}, {0, 1, nil}}, never},
		"closed by hand counts":            {[]run{{0, 0, nil}, {0, 0, nil}, {0, 0, nil}}, never},
		"program missing":                  {[]run{{0, 0, errors.New("x")}, {0, 0, errors.New("x")}, {0, 0, errors.New("x")}}, never},
		"exactly a minute":                 {[]run{{0, 1, nil}, {30 * time.Second, 1, nil}, {30 * time.Second, 1, nil}}, never},
		"a page that always hangs":         {[]run{{time.Minute, ExitHung, nil}, {time.Minute, ExitHung, nil}, {time.Minute, ExitHung, nil}}, never},
		"updates do not count":             {[]run{{0, 1, nil}, {0, 1, nil}, {0, ExitRestart, nil}, {0, ExitRestart, nil}, {0, ExitDesktop, nil}}, never},
		"rare crashes are forgiven":        {[]run{{0, 1, nil}, {31 * time.Second, 1, nil}, {31 * time.Second, 1, nil}, {time.Hour, ExitDesktop, nil}}, never},
		"only recent crashes count":        {[]run{{0, 1, nil}, {time.Hour, 1, nil}, {0, 1, nil}, {0, 1, nil}}, never},
		"cancelled shutdowns do not count": {[]run{{0, 0, nil}, {0, 0, nil}, {0, 0, nil}, {0, 0, nil}, {0, ExitDesktop, nil}}, func(n int) bool { return n < 5 }},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			clock := time.Unix(0, 0)
			launches := 0
			launch := func() (int, error) {
				if launches == len(test.runs) {
					t.Fatal("launched once too many")
				}
				r := test.runs[launches]
				launches++
				clock = clock.Add(r.lasts)
				return r.code, r.err
			}
			Supervise(slog.New(slog.DiscardHandler), launch,
				func() bool { return test.ended(launches) }, func() time.Time { return clock })
			if launches != len(test.runs) {
				t.Errorf("stopped after %d launches", launches)
			}
		})
	}
}
