package preferences

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"tivilauncher/internal/config"
)

func TestSaveKeepsWhatThePageDoesNotShow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	before := `{"version":1,"jellyfin":{"url":"https://tv.example","device":"salon"},"startup":[{"exe":"a.exe","args":["--x","two words","q\"uote"]}]}`
	if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	want, err := config.LoadLauncher(path)
	if err != nil {
		t.Fatal(err)
	}
	if refused := Save(path, Settings{}, From(want)); refused != "" {
		t.Fatalf("refused %q", refused)
	}
	if got, err := config.LoadLauncher(path); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v, %v\nwant %+v", got, err, want)
	}
}

func TestSaveRefuses(t *testing.T) {
	for want, change := range map[string]func(*Settings){
		"":            func(s *Settings) { s.Server = "tv.example/web/index.html"; s.Apps[0].Hidden = true },
		FieldServer:   func(s *Settings) { s.Server = "http://tv.example" },
		FieldClientID: func(s *Settings) { s.ClientID = "a b" },
		FieldApps:     func(s *Settings) { s.Apps[1].Name = " " },
		FieldStartup:  func(s *Settings) { s.Startup = []Program{{}} },
		FieldModel:    func(s *Settings) { s.Assistant.Model = "a model" },
		FieldFile:     func(s *Settings) { s.UI.Theme = "../x" },
	} {
		path := filepath.Join(t.TempDir(), "launcher.json")
		s := From(config.DefaultLauncher())
		change(&s)
		if got := Save(path, From(config.DefaultLauncher()), s); got != want {
			t.Errorf("refused %q, want %q", got, want)
		}
		if _, err := os.Stat(path); (err == nil) != (want == "") {
			t.Errorf("%q: file written: %v", want, err == nil)
		}
	}
	s := From(config.DefaultLauncher())
	for i := range s.Apps {
		s.Apps[i].Hidden = true
	}
	if got := Save(filepath.Join(t.TempDir(), "l.json"), Settings{}, s); got != FieldApps {
		t.Errorf("an empty home screen gave %q", got)
	}
}

func TestSaveKeepsWhatTheTVChanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	last := From(config.DefaultLauncher())
	if err := config.EditLauncher(path, func(l *config.Launcher) error {
		l.Jellyfin.URL, l.UI.Theme, l.Apps[0].Hidden = "https://tv.example", "graphite", true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s := From(config.DefaultLauncher())
	s.Chat, s.Apps[1].Name = true, "Films"
	if refused := Save(path, last, s); refused != "" {
		t.Fatalf("refused %q", refused)
	}
	got, err := config.LoadLauncher(path)
	if err != nil || got.Jellyfin.URL == "" || got.UI.Theme != "graphite" || !got.Apps[0].Hidden {
		t.Errorf("undid the TV: %+v, %v", got, err)
	}
	if !got.Twitch.Chat || got.Apps[1].Name != "Films" {
		t.Errorf("lost the change: %+v", got)
	}
}

func TestSaveWritesTheKeyboardAndTheAssistant(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	last := From(config.DefaultLauncher())
	s := last
	s.UI.Keyboard = "abc"
	s.Assistant = config.Assistant{Engine: config.EngineClaude, Model: " qwen3.5:4b ", ClaudeModel: "claude-sonnet-5-6", GroqModel: "openai/gpt-oss-20b"}
	if refused := Save(path, last, s); refused != "" {
		t.Fatalf("refused %q", refused)
	}
	got, err := config.LoadLauncher(path)
	want := config.Assistant{Engine: config.EngineClaude, Model: "qwen3.5:4b", ClaudeModel: "claude-sonnet-5-6", GroqModel: "openai/gpt-oss-20b"}
	if err != nil || got.UI.Keyboard != "abc" || got.Assistant != want {
		t.Errorf("got %+v, %+v, %v", got.UI, got.Assistant, err)
	}
}

func TestPinnedSiteIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	if err := config.EditLauncher(path, func(l *config.Launcher) error {
		l.Apps = append(l.Apps, config.App{ID: "site-arte-tv", Name: "Arte", URL: "https://www.arte.tv/", Hue: 91})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	before, err := config.LoadLauncher(path)
	if err != nil {
		t.Fatal(err)
	}
	last := From(before)
	if slices.Contains(Missing(last), "site-arte-tv") {
		t.Error("a site has no program to miss")
	}
	s := From(before)
	s.Apps[len(s.Apps)-1].Name = "Arte TV"
	s.Apps[0], s.Apps[len(s.Apps)-1] = s.Apps[len(s.Apps)-1], s.Apps[0]
	if refused := Save(path, last, s); refused != "" {
		t.Fatalf("refused %q", refused)
	}
	got, err := config.LoadLauncher(path)
	if err != nil || got.Apps[0].URL != "https://www.arte.tv/" || got.Apps[0].Name != "Arte TV" {
		t.Errorf("%+v, %v", got.Apps, err)
	}
}

func TestSavePhotoFolders(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	last := From(config.DefaultLauncher())
	s := From(config.DefaultLauncher())
	// As pasted from the Explorer, twice.
	s.Photos = []string{`"D:\Photos\"`, ` \\nas\partage\Vacances `, `D:\Photos`, ""}
	if refused := Save(path, last, s); refused != "" {
		t.Fatalf("refused %q", refused)
	}
	got, err := config.LoadLauncher(path)
	if want := []string{`D:\Photos`, `\\nas\partage\Vacances`}; err != nil || !slices.Equal(got.Photos.Folders, want) {
		t.Errorf("%q, %v", got.Photos.Folders, err)
	}
	// Without one of them, that the page still knows as it was typed.
	last, s = s, From(got)
	last.Photos = slices.Clone(last.Photos)
	s.Photos = last.Photos[1:2]
	if refused := Save(path, last, s); refused != "" {
		t.Fatalf("refused %q", refused)
	}
	if got, err := config.LoadLauncher(path); err != nil || !slices.Equal(got.Photos.Folders, []string{`\\nas\partage\Vacances`}) {
		t.Errorf("%q, %v", got.Photos.Folders, err)
	}
	last = s
	s.Photos = []string{"Photos"}
	if refused := Save(path, last, s); refused != FieldPhotos {
		t.Errorf("refused %q", refused)
	}
}

// The TV and the window of the PC change the same lists.
func TestSaveMergesTheLists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	edit := func(change func(l *config.Launcher)) {
		t.Helper()
		if err := config.EditLauncher(path, func(l *config.Launcher) error { change(l); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	edit(func(l *config.Launcher) {
		l.Startup = []config.Program{{Exe: "a.exe"}, {Exe: "b.exe"}}
		l.Photos.Folders = []string{`C:\a`, `C:\b`}
	})
	before, err := config.LoadLauncher(path)
	if err != nil {
		t.Fatal(err)
	}
	last, s := From(before), From(before)
	edit(func(l *config.Launcher) { // the TV
		l.Startup = []config.Program{{Exe: "b.exe"}, {Exe: "tv.exe", Args: []string{"two words"}}}
		l.Photos.Folders = append(l.Photos.Folders, `C:\tv`)
		l.Apps[0].Hue = 200
		l.Apps = append(slices.Delete(l.Apps, 1, 2), config.App{ID: "tv", Name: "TV", Exe: "tv.exe"})
		l.Apps[1], l.Apps[2] = l.Apps[2], l.Apps[1]
	})
	s.Startup = append(s.Startup, Program{Exe: "pc.exe"})
	s.Photos = s.Photos[1:]
	s.Apps[0].Name = "Vidéos"
	s.Apps[1].Name = "Films" // that the TV removed
	s.Apps = append(s.Apps, App{ID: "pc", Name: "PC", Exe: "pc.exe"})
	if refused := Save(path, last, s); refused != "" {
		t.Fatalf("refused %q", refused)
	}
	got, err := config.LoadLauncher(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := []Program{{"b.exe", ""}, {"pc.exe", ""}, {"tv.exe", `"two words"`}}; !slices.Equal(From(got).Startup, want) {
		t.Errorf("startup %+v", got.Startup)
	}
	if want := []string{`C:\b`, `C:\tv`}; !slices.Equal(got.Photos.Folders, want) {
		t.Errorf("photos %q", got.Photos.Folders)
	}
	ids := func(list []config.App) (all []string) {
		for _, a := range list {
			all = append(all, a.ID)
		}
		return all
	}
	want := slices.Clone(before.Apps)
	want = append(slices.Delete(want, 1, 2), config.App{ID: "tv"}, config.App{ID: "pc"})
	want[1], want[2] = want[2], want[1]
	if !slices.Equal(ids(got.Apps), ids(want)) || got.Apps[0].Name != "Vidéos" || got.Apps[0].Hue != 200 {
		t.Errorf("apps %q, %+v", ids(got.Apps), got.Apps[0])
	}
}
