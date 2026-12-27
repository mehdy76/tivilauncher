// Package module is what a part of the launcher gives for the core to show it
// without knowing its name. internal/modules lists them.
package module

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"
)

// Module describes a part of the launcher. Nothing runs before New.
type Module struct {
	// ID names it everywhere: its tile and its icon, the screen that the tile opens,
	// its state in the snapshots, its section of launcher.json, and what it is asked
	// aloud.
	ID   string
	Name string // of the tile
	Hue  int    // 0-359
	// Screens are those that it has besides the one of the tile.
	Screens []string
	// Settings returns an empty section of launcher.json, to read the file into.
	Settings func() Settings
	Orders   []Order
	New      func(Host) Service
}

// Settings are written in launcher.json as they are. The core shares them: a change
// is another value.
type Settings interface {
	// Validate starts its error with the name of the field.
	Validate() error
}

// Order is a sentence that opens the module: it has a word of each group, and no
// word that is neither in a group nor a filler. Words have no accents nor capitals.
type Order struct {
	Groups  [][]string
	Fillers []string
	// Number tells the page more about what was asked.
	Number func(said []string, now time.Time) int
}

// Host is what the core offers to a module.
type Host struct {
	Log      *slog.Logger
	Changed  func()          // State has something new
	Language func() string   // such as "fr"
	Settings func() Settings // as last saved
	Save     func(Settings)  // the page tells when it fails
}

// Service is a module that runs. Its methods are called from any goroutine.
type Service interface {
	// Run works until ctx is done. It is called once, and State before it too.
	Run(ctx context.Context)
	// State is what the page shows. It must not be modified later.
	State() any
	// Call does what the screens of the module ask for.
	Call(ctx context.Context, method string, argument json.RawMessage) (any, error)
	// Tool is what the assistant may ask for. It only tells: it opens nothing.
	Tool(language string) Tool
}

// Tool is a question that a model may ask.
type Tool struct {
	Name        string
	Description string            // for the model, in English
	Texts       map[string]string // arguments it may give, and what each one is
	Advice      string            // when to call it, in the language of the user
	// Call answers the model. ok is false when it could not.
	Call func(ctx context.Context, arguments json.RawMessage) (text string, ok bool)
}
