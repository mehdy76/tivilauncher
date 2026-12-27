package video

import (
	"flag"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestOrderGoesThroughTheCommandLine(t *testing.T) {
	for _, order := range []Order{
		{Path: `C:\Films\-- a "film".mkv`, Restart: true},
		{Path: `\\nas\films\été.mkv`},
		{Do: Toggle}, {Do: Seek, Value: 12.5}, {Do: Skip, Value: -10}, {Do: Subtitle}, {Do: Speed, Value: 1.25},
	} {
		var got Order
		flags := flag.NewFlagSet("", flag.ContinueOnError)
		got.Flags(flags)
		if err := flags.Parse(order.Args()); err != nil || got != order || got.Validate() != nil {
			t.Errorf("%+v became %+v, %v, %v", order, got, err, got.Validate())
		}
	}
}

func TestOrdersRefused(t *testing.T) {
	for _, order := range []Order{
		{}, {Path: "film.mkv"}, {Path: `https://site/film.mkv`}, {Path: `C:\a://b.mkv`}, {Path: `\\.\pipe\x`}, {Path: `\\?\C:\x`},
		{Path: "C:\\a\nb.mkv"}, {Do: "quit"}, {Do: Seek, Value: -1}, {Do: Seek, Value: math.NaN()}, {Do: Skip, Value: 1e7},
		{Do: Audio, Value: 1.5}, {Do: Subtitle, Value: -1}, {Do: Speed, Value: 3}, {Do: Speed},
	} {
		if order.Validate() == nil {
			t.Errorf("accepted %+v", order)
		}
	}
}

func TestNow(t *testing.T) {
	start := time.Now()
	for _, test := range []struct {
		playing Playing
		want    float64
	}{
		{Playing{Position: 5, Speed: 2, Duration: 100}, 25},
		{Playing{Position: 5, Speed: 2, Duration: 100, Paused: true}, 5},
		{Playing{Position: 5, Speed: 2, Duration: 100, Loading: true}, 5},
		{Playing{Position: 95, Speed: 1, Duration: 100}, 100},
		{Playing{Position: 95, Speed: 1}, 105},
	} {
		test.playing.At = start
		if got := test.playing.Now(start.Add(10 * time.Second)); got != test.want {
			t.Errorf("%+v: %v", test.playing, got)
		}
	}
}

func TestTitle(t *testing.T) {
	for name, want := range map[string]string{
		"The.Bear.S03E01.1080p.WEB.H264-GRP.mkv":           "The Bear S03E01",
		"The.Bear.S03E01.Tomorrow.1080p.mkv":               "The Bear S03E01",
		"Dune.Part.Two.2024.2160p.UHD.BluRay.x265-GRP.mkv": "Dune Part Two (2024)",
		"the.office.us.s02e01e02.720p.bluray.x264.mkv":     "The office us S02E01-E02",
		"Show_Name_1x05_HDTV.avi":                          "Show Name S01E05",
		"Blade.Runner.2049.2017.1080p.BluRay.x264-GRP.mkv": "Blade Runner 2049 (2017)",
		"1917.2019.1080p.BluRay.mkv":                       "1917 (2019)",
		"S.W.A.T.2017.S05E03.720p.HDTV.x264.mkv":           "S.W.A.T. (2017) S05E03",
		"[Group] Some Anime - 05 [1080p].mkv":              "Some Anime - 05",
		"Mr. Robot S01E01 1080p.mp4":                       "Mr. Robot S01E01",
		"Le Jeu (2018) [1080p].mkv":                        "Le Jeu (2018)",
		"Serie.s01.e02.mkv":                                "Serie S01E02",
		"Paris.Saison 2.VOSTFR.1080p.mkv":                  "Paris S02",
		"été à la mer.mp4":                                 "été à la mer",
		"Vacances (août).mp4":                              "Vacances (août)",
		"VID_20260714_153012.mp4":                          "VID 20260714 153012",
		"S01E01.mkv":                                       "S01E01",
		"1080p.mkv":                                        "1080p",
		"....mkv":                                          "...",
		"2012.mkv":                                         "2012",
		"X.264.mkv":                                        "X 264",
	} {
		if got := Title(`C:\Films\` + name); got != want {
			t.Errorf("%s: %q, not %q", name, got, want)
		}
	}
}

func TestNeighbours(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"S1E10.mkv", "s1e2.MP4", "S1E1.mkv", "S1E02.fr.srt", "._S1E3.mkv", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "S1E5.mkv"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ name, previous, next string }{
		{"S1E1.mkv", "", "s1e2.MP4"},
		{"S1E2.mp4", "S1E1.mkv", "S1E10.mkv"}, // Windows ignores the case
		{"S1E10.mkv", "s1e2.MP4", ""},
		{"gone.mkv", "", ""},
	} {
		previous, next := Neighbours(filepath.Join(dir, test.name))
		base := func(path string) string {
			if path == "" {
				return ""
			}
			return filepath.Base(path)
		}
		if base(previous) != test.previous || base(next) != test.next {
			t.Errorf("%s: %q, %q", test.name, previous, next)
		}
	}
	if previous, next := Neighbours(filepath.Join(dir, "none", "a.mkv")); previous+next != "" {
		t.Error("a folder that is not there has videos")
	}
}

func TestPlaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), ResumeFile)
	now := time.Now()
	places := OpenPlaces(path)
	keep := func(file string, position, duration float64) {
		t.Helper()
		if err := places.Keep(file, position, duration, now); err != nil {
			t.Fatal(err)
		}
	}
	const film = `C:\Films\A film.mkv`
	for _, test := range []struct{ position, duration, want float64 }{
		{59, 6000, 0}, {1200, 6000, 1200}, {30, 6000, 0}, {1200, 6000, 1200}, {5800, 6000, 0}, {1200, 0, 0},
	} {
		keep(film, test.position, test.duration)
		if got := OpenPlaces(path).Of(`c:\films\a FILM.mkv`); got != test.want {
			t.Errorf("stopped at %v of %v: %v", test.position, test.duration, got)
		}
	}
	for i := range maxPlaces + 5 {
		keep(strconv.Itoa(i), 100, 6000)
	}
	if len(places.list) != maxPlaces || places.Of("0") != 0 || places.Of(strconv.Itoa(maxPlaces+4)) != 100 {
		t.Errorf("%d remembered", len(places.list))
	}
	keep(film, 100, 6000)
	if data, _ := os.ReadFile(path); strings.Contains(strings.ToLower(string(data)), "film") {
		t.Error("the file names what was watched")
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if OpenPlaces(path).Of(film) != 0 {
		t.Error("read a broken file")
	}
}

func TestSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), SettingsFile)
	if ReadSettings(path) != DefaultSettings() {
		t.Error("not the default ones")
	}
	chosen := Settings{AudioLanguage: "fre", SubtitleLanguage: NoSubtitles, SubtitleSize: 140, Fit: FitFill, Passthrough: true}
	late := chosen
	late.SubtitleDelay, late.AudioDelay = 1.5, -0.2
	if err := late.Save(path); err != nil || ReadSettings(path) != chosen {
		t.Errorf("%v, %+v", err, ReadSettings(path))
	}
	for _, change := range []func(*Settings){
		func(s *Settings) { s.SubtitleSize = 10 }, func(s *Settings) { s.Fit = "" }, func(s *Settings) { s.AudioLanguage = "a,b" },
		func(s *Settings) { s.AudioDelay = math.NaN() }, func(s *Settings) { s.SubtitleDelay = 31 },
	} {
		bad := DefaultSettings()
		change(&bad)
		if bad.Validate() == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	if err := os.WriteFile(path, []byte(`{"subtitleSize":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if ReadSettings(path) != DefaultSettings() {
		t.Error("read bad settings")
	}
}
