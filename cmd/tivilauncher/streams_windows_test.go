package main

import (
	"os"
	"path/filepath"
	"testing"

	"tivilauncher/internal/stage"
	"tivilauncher/internal/twitch"
)

func TestStreamsOfPlayer(t *testing.T) {
	l := testLauncher(t)
	dir := filepath.Dir(l.livesFile)
	for name, content := range map[string]string{twitch.PlayingFile: `["zed","kodi","No!"]`, twitch.OthersFile: `[{"login":"kodi","name":"Kodi","thumbnail":"k.jpg"}]`} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	l.streamsChanged()
	if l.Stream("zed", "full") == nil {
		t.Error("the player is closed")
	}
	l.arrange(func(s *stage.Stage) { s.Full(playerID) })
	streams := l.Snapshot().Stage.Open[0].Streams
	if len(streams) != 2 || streams[0] != (OpenStream{Login: "zed", Name: "zed"}) || streams[1] != (OpenStream{"kodi", "Kodi", "k.jpg"}) {
		t.Errorf("%+v", streams)
	}
	l.channel = "kodi" // the last one asked for
	if channel := l.phoneShow("").(PhoneView).Channel; channel != "zed" {
		t.Errorf("a phone is told %q", channel)
	}
	if l.streamIndex("kodi") != 1 || l.streamIndex("") != 0 || l.streamIndex("gone") != 0 {
		t.Error("the wrong picture")
	}
	if l.Stream("gone", "full") == nil || l.Stream("zed", "x") == nil {
		t.Error("accepted something unknown")
	}
	if err := l.Stream("zed", "corner"); err != nil || l.Snapshot().Stage.Open[0].Mode != stage.Corner {
		t.Errorf("not in the corner: %v", err)
	}
	l.appClosed(playerID, false)
	l.arrange(func(s *stage.Stage) { s.Full(playerID) })
	if streams := l.Snapshot().Stage.Open[0].Streams; streams != nil {
		t.Errorf("those of the last time: %+v", streams)
	}
}
