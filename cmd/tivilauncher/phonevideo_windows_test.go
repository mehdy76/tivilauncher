package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"tivilauncher/internal/video"
)

func TestPhoneVideo(t *testing.T) {
	at := time.Date(2026, 12, 27, 20, 0, 0, 0, time.UTC)
	got := phoneVideo(video.Playing{
		Path: `C:\Videos\secret.mkv`, Title: "Film", Position: 10, At: at, Duration: 100, Speed: 2,
	}, at.Add(5*time.Second))
	if got.Position != 20 || got.Title != "Film" || got.App != videoID {
		t.Errorf("got %+v", got)
	}
	told, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, unwanted := range []string{"secret", "path", "null"} {
		if strings.Contains(string(told), unwanted) {
			t.Errorf("%s in %s", unwanted, told)
		}
	}
}

func TestVideoOrder(t *testing.T) {
	for _, test := range []struct {
		argument string
		want     video.Order
		refused  bool
	}{
		{argument: `{"do":"toggle"}`, want: video.Order{Do: video.Toggle}},
		{argument: `{"do":"seek","value":12.5}`, want: video.Order{Do: video.Seek, Value: 12.5}},
		{argument: `{"do":"skip","value":-10}`, want: video.Order{Do: video.Skip, Value: -10}},
		{argument: `{"do":"subtitle","value":0}`, want: video.Order{Do: video.Subtitle}},
		{argument: `{"do":"speed","value":1.5}`, want: video.Order{Do: video.Speed, Value: 1.5}},
		{argument: `{"do":""}`, refused: true},
		{argument: `{"do":"quit"}`, refused: true},
		{argument: `{"do":"play","path":"C:\\a.mkv"}`, refused: true},
		{argument: `{"do":"next","restart":true}`, refused: true},
		{argument: `{"do":"seek","value":-1}`, refused: true},
		{argument: `{"do":"audio","value":1.5}`, refused: true},
		{argument: `{"do":"speed","value":3}`, refused: true},
		{argument: `[]`, refused: true},
	} {
		got, err := videoOrder(json.RawMessage(test.argument))
		if (err != nil) != test.refused || got != test.want {
			t.Errorf("%s: got %+v, %v", test.argument, got, err)
		}
	}
}
