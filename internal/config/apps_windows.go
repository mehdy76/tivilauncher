package config

import (
	"strings"

	"golang.org/x/sys/windows/registry"
)

// The external applications of a new installation, where their installers put them.

func youtubeApp() App {
	return App{
		ID: "youtube", Name: "YouTube", Icon: "youtube", Hue: 25,
		Exe: `%LOCALAPPDATA%\Programs\VacuumTube\VacuumTube.exe`,
		// The second one keeps the video drawn while something covers it.
		Args: []string{"--fullscreen", "--disable-features=CalculateNativeWinOcclusion"}, Source: SourceYouTube,
	}
}

func jellyfinApp() App {
	return App{
		ID: "jellyfin", Name: "Jellyfin", Icon: "jellyfin", Hue: 295,
		Exe:  `%ProgramFiles%\Jellyfin\Jellyfin Media Player\JellyfinMediaPlayer.exe`,
		Args: []string{"--tv", "--fullscreen"}, Source: SourceJellyfin,
	}
}

func steamApp() App {
	return App{
		ID: "steam", Name: "Steam", Icon: "steam", Hue: 215,
		Exe: `%ProgramFiles(x86)%\Steam\steam.exe`,
		// The first one when Steam starts, the second one when it runs already.
		Args: []string{"-bigpicture", "steam://open/bigpicture"},
	}
}

// Steam reports whether the application is Steam, which internal/apps handles apart.
func (a App) Steam() bool {
	exe := strings.ToLower(a.Exe)
	return exe == "steam.exe" || strings.HasSuffix(exe, `\steam.exe`)
}

func isVacuumTube(exe string) bool { return strings.HasSuffix(strings.ToLower(exe), `\vacuumtube.exe`) }

// Expand gives the program that a configured path names, with its %VARIABLES%.
func Expand(exe string) (string, error) {
	path, err := registry.ExpandString(exe)
	if err != nil {
		return exe, nil
	}
	return path, nil
}
