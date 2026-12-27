package main

import (
	"context"
	"encoding/json"
	"testing"

	"tivilauncher/internal/module"
)

type fakeModule struct{ asked string }

func (*fakeModule) Run(context.Context)     {}
func (*fakeModule) State() any              { return "state" }
func (*fakeModule) Tool(string) module.Tool { return module.Tool{} }
func (f *fakeModule) Call(_ context.Context, method string, argument json.RawMessage) (any, error) {
	f.asked = method + string(argument)
	return "answer", nil
}

func TestModules(t *testing.T) {
	fake := &fakeModule{}
	l := &Launcher{modules: []running{{module.Module{ID: "tides", Screens: []string{"harbour"}}, fake}}}
	if answer, err := l.CallModule(t.Context(), "tides", "find", json.RawMessage(`"x"`)); err != nil || answer != "answer" || fake.asked != `find"x"` {
		t.Errorf("answered %v, %v to %q", answer, err, fake.asked)
	}
	if _, err := l.CallModule(t.Context(), "moon", "find", nil); err == nil {
		t.Error("an unknown module answered")
	}
	if !l.ofModule("tides") || !l.ofModule("harbour") || l.ofModule("settings") {
		t.Error("wrong screens")
	}
	if states := l.moduleStates(); len(states) != 1 || states["tides"] != "state" {
		t.Errorf("states %v", states)
	}
}
