package config

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// The external applications of a new installation: the first of the places where
// one is, else the name of its program, to be found in the PATH.

const (
	steamName   = "steam"
	steamAppID  = "com.valvesoftware.Steam" // of Flathub
	youtubeName = "vacuumtube"
	youtubeID   = "rocks.shy.VacuumTube"
)

// flatpak is the program that Flatpak makes to start an application, for all the
// users then for this one.
func flatpak(id string) []string {
	places := []string{"/var/lib/flatpak/exports/bin/" + id}
	if home, err := os.UserHomeDir(); err == nil {
		places = append(places, filepath.Join(home, ".local/share/flatpak/exports/bin", id))
	}
	return places
}

func installed(otherwise string, places ...string) string {
	for _, place := range places {
		if isProgram(place) {
			return place
		}
	}
	return otherwise
}

func isProgram(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

func youtubeApp() App {
	return App{
		ID: "youtube", Name: "YouTube", Icon: "youtube", Hue: 25,
		Exe:  installed(youtubeName, append([]string{"/usr/bin/vacuumtube", "/opt/VacuumTube/vacuumtube"}, flatpak(youtubeID)...)...),
		Args: []string{"--fullscreen"}, Source: SourceYouTube,
	}
}

// Jellyfin Media Player became Jellyfin Desktop: either may be there.
func jellyfinApp() App {
	places := []string{"/usr/bin/jellyfin-desktop"}
	places = append(places, flatpak("org.jellyfin.JellyfinDesktop")...)
	places = append(places, "/usr/bin/jellyfinmediaplayer")
	places = append(places, flatpak("com.github.iwalton3.jellyfin-media-player")...)
	return App{
		ID: "jellyfin", Name: "Jellyfin", Icon: "jellyfin", Hue: 295,
		Exe:  installed("jellyfinmediaplayer", places...),
		Args: []string{"--tv", "--fullscreen"}, Source: SourceJellyfin,
	}
}

func steamApp() App {
	// Ubuntu, Valve, Flatpak, Snap.
	places := append([]string{"/usr/games/steam", "/usr/bin/steam"}, flatpak(steamAppID)...)
	return App{
		ID: "steam", Name: "Steam", Icon: "steam", Hue: 215,
		Exe: installed(steamName, append(places, "/snap/bin/steam")...),
		// The first one when Steam starts, the second one when it runs already.
		Args: []string{"-bigpicture", "steam://open/bigpicture"},
	}
}

// Steam reports whether the application is Steam, which internal/apps handles apart.
func (a App) Steam() bool {
	name := filepath.Base(a.Exe)
	return name == steamName || name == steamAppID
}

func isVacuumTube(exe string) bool {
	return slices.Contains([]string{youtubeName, "VacuumTube", youtubeID}, filepath.Base(exe))
}

// Expand gives the program that a configured path names: $VARIABLES, a ~ at its
// start, or a name alone, which is looked for in the PATH. No shell reads it. It
// does not tell whether a whole path leads to a program.
func Expand(exe string) (string, error) {
	path := os.Expand(exe, func(name string) string {
		if value, found := os.LookupEnv(name); found {
			return value
		}
		return "${" + name + "}" // as Windows, which leaves what it does not know
	})
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(home, path[1:])
	}
	switch {
	case filepath.IsAbs(path):
		return path, nil
	case path == "" || strings.ContainsRune(path, '/'):
		return "", errors.New("expected a whole path, or the name of a program")
	}
	return exec.LookPath(path)
}
