// Package module is what a part of the launcher gives for the core to show it
// without knowing its name. internal/modules lists them.
package module

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"os"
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
	// Phone are the methods of Call that a phone may use. With none, it is not told the
	// state either.
	Phone []string
	New   func(Host) Service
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
	Secret   Secret          // of this module alone
	Shown    func() bool     // one of its own screens is, with no application over it
	AtHome   func() bool     // the home screen is, where it may have a row
	Pictures Pictures
}

// Pictures are those of the PC that the page can show. It asks for them by an ID, and
// never tells a path. The methods wait for the disk, but Folders and Picture.
type Pictures interface {
	// Folders of photos were chosen on the PC. Shares of the network may be among them.
	Folders() []string
	// Picture gives an ID to a file of a folder.
	Picture(folder string, file fs.FileInfo) Picture
	// Cover is the ID of a picture that stands for a folder, or "".
	Cover(ctx context.Context, folder string) string
	// Taken is when a picture was taken, else the date of its file.
	Taken(path string) time.Time
}

// Picture is a file that the page can show.
type Picture struct {
	ID    string    // "" when it cannot
	Taken time.Time // zero unless it is known already
}

// Secret is a small encrypted file. secret.File is one.
type Secret interface {
	Load() ([]byte, error) // nil when there is none
	Save(data []byte) error
	Delete() error // succeeds when there is none
}

// SecretFile is the name of the secret of a module, in the folder of the data. The
// settings window of the PC opens the same.
func SecretFile(id string) string { return id + ".secret" }

// Service is a module that runs. Its methods are called from any goroutine.
type Service interface {
	// Run works until ctx is done. It is called once, and State before it too.
	Run(ctx context.Context)
	// State is what the page shows. It must not be modified later.
	State() any
	// Call does what the screens of the module ask for.
	Call(ctx context.Context, method string, argument json.RawMessage) (any, error)
	// Tool is what the assistant may ask for. It only tells: it opens nothing. One
	// without a name is left out.
	Tool(language string) Tool
}

// Exchanger is a Service that gives files to the phones, and keeps those that they send.
// It decides which: the core only carries them.
type Exchanger interface {
	// Give opens the file of a ticket that a phone was given through Call.
	Give(ctx context.Context, ticket string) (*os.File, error)
	// Take answers the phone, unless it takes nothing.
	Take(ctx context.Context, sent Sent) (any, error)
}

// Watcher is a Service that knows files of the PC which a phone may play on the TV.
type Watcher interface {
	// Watchable returns "" when it may, or why not, for the phone to say it.
	Watchable(ctx context.Context, path string) (refusal string, err error)
}

// Sent is a file that comes from a phone.
type Sent struct {
	Folder, Name string
	Size         int64
	Modified     time.Time // zero when the phone does not know
	Body         io.Reader // fails when the phone leaves
}

// Tool is a question that a model may ask.
type Tool struct {
	Name        string
	Description string            // for the model, in English
	Texts       map[string]string // arguments it may give, and what each one is
	Advice      string            // when to call it, in the language of the user
	// Strangers tells that the answer has words that anybody can write: the model then
	// opens nothing before the next question.
	Strangers bool
	// Call answers the model. ok is false when it could not.
	Call func(ctx context.Context, arguments json.RawMessage) (text string, ok bool)
}
