package media

import "testing"

func TestMatches(t *testing.T) {
	const (
		tube     = `C:\Users\me\AppData\Local\Programs\VacuumTube\VacuumTube.exe`
		jellyfin = `C:\Program Files\Jellyfin\Jellyfin Media Player\JellyfinMediaPlayer.exe`
		twitch   = `C:\Program Files\TiviLauncher\tivilauncher-twitch.exe`
		browser  = `C:\Program Files\TiviLauncher\tivilauncher-browser.exe`
		edge     = `C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`
		videos   = `C:\Program Files\TiviLauncher\tivilauncher-video.exe`
	)
	for _, test := range []struct {
		appID, exe string
		want       bool
	}{
		{"rocks.shy.VacuumTube", tube, true},
		{"electron.app.VacuumTube", tube, true},
		{"VACUUMTUBE.EXE", tube, true},
		{"VacuumTubeOther.exe VacuumTube", tube, true},
		{"VacuumTubeOther.exe", tube, false},
		{"JellyfinMediaPlayer.exe", jellyfin, true},
		{`{6D809377-6AF0-444B-8957-A3773F02200E}\Jellyfin\Jellyfin Media Player\JellyfinMediaPlayer.exe`, jellyfin, true},
		{"JellyfinMediaPlayer.exe", tube, false},
		{"msedgewebview2.exe", twitch, true}, // as seen on Windows 11
		{"tivilauncher-twitch.exe", twitch, true},
		{"msedgewebview2.exe", browser, true},
		{"msedgewebview2.exe", edge, false},
		{"msedgewebview2.exe", tube, false},
		{"MSEdge", edge, true},
		{"MSEdge", twitch, false},
		{"mpv.exe", videos, true}, // as seen on Windows 11
		{"mpv.net.exe", videos, false},
		{"mpvnet.exe", videos, false},
		{"msedgewebview2.exe", videos, false},
		{"mpv.exe", twitch, false},
		{"", tube, false},
		{"rocks.shy.VacuumTube", "", false},
	} {
		if got := matches(test.appID, test.exe); got != test.want {
			t.Errorf("%q, %s: %v", test.appID, test.exe, got)
		}
	}
}
