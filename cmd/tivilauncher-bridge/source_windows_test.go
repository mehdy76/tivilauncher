package main

import (
	"errors"
	"testing"

	"tivilauncher/internal/remotefilter"
)

func TestChooseSource(t *testing.T) {
	off := errors.New("off")
	active := remotefilter.State{Paired: true, Version: "1.0.0.0"}
	other := remotefilter.State{Paired: true}
	for name, c := range map[string]struct {
		state    remotefilter.State
		tracing  error
		packaged bool
		want     source
		fails    bool
	}{
		"filter, trace on":                 {active, nil, true, sourceFilter, false},
		"filter, trace off":                {active, off, true, sourceFilter, false},
		"no filter, trace on":              {other, nil, false, sourceTrace, false},
		"no filter, trace off":             {other, off, false, 0, true},
		"package that does not serve":      {other, off, true, 0, true},
		"no remote, trace on":              {remotefilter.State{}, nil, true, sourceTrace, false},
		"no remote, trace off, package":    {remotefilter.State{}, off, true, sourceFilter, false},
		"no remote, trace off, no package": {remotefilter.State{}, off, false, 0, true},
	} {
		got, err := chooseSource(c.state, c.tracing, func() bool { return c.packaged })
		if got != c.want || errors.Is(err, errNoSource) != c.fails {
			t.Errorf("%s: %v, %v", name, got, err)
		}
	}
}

func TestMustSwitch(t *testing.T) {
	for name, c := range map[string]struct {
		used, found source
		err         error
		want        bool
	}{
		"same":                       {sourceFilter, sourceFilter, nil, false},
		"filter gone, trace on":      {sourceFilter, sourceTrace, nil, true},
		"filter gone, trace off":     {sourceFilter, 0, errNoSource, true},
		"filter arrived":             {sourceTrace, sourceFilter, nil, true},
		"trace off from the restart": {sourceTrace, 0, errNoSource, false},
		"cannot look":                {sourceFilter, 0, errors.New("busy"), false},
	} {
		if got := mustSwitch(c.used, c.found, c.err); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
