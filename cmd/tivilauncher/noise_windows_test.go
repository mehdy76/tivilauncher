package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"tivilauncher/internal/assistant"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestMakeNoise(t *testing.T) {
	l := testLauncher(t)
	var started, stopped atomic.Int32
	l.soundNoise = func(wav []byte) {
		if wav == nil {
			stopped.Add(1)
		} else {
			started.Add(1)
		}
	}
	l.noiseClient = &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("RIFF\x00\x00\x00\x00WEBPVP8 "))}, nil
	})}
	var failure error
	l.writeRecipe = func(context.Context, string, string) ([]byte, error) {
		return []byte(`{"title":"Vache","word":"MEUH","emojis":["🐄"],"layers":[{"wave":"saw","length":1,"pitch":[150],"loud":[1]}]}`), failure
	}
	view := func() NoiseView { return l.Snapshot().Noise }
	page := l.noisePictures(http.NotFoundHandler())
	get := func(path string) int {
		w := httptest.NewRecorder()
		page.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w.Code
	}

	go l.MakeNoise(t.Context(), "")
	eventually(t, "that there is none to make again", func() bool { return view().Code == noiseNone })
	l.StopNoise()
	eventually(t, "the end of it", func() bool { return view().Status == "" })

	go l.MakeNoise(t.Context(), "bruit de vache")
	eventually(t, "the noise", func() bool { return view().Status == noisePlays && started.Load() == 1 })
	if v := view(); v.Word != "MEUH" || v.Emoji != "🐄" || len(v.Levels) == 0 || get(v.Image) != http.StatusOK || get("/noise/0") != http.StatusNotFound {
		t.Errorf("%+v", v)
	}
	l.StopNoise()
	eventually(t, "silence", func() bool { return view().Status == "" && stopped.Load() == 1 })

	go l.MakeNoise(t.Context(), "")
	eventually(t, "the same again", func() bool { return view().Word == "MEUH" && started.Load() == 2 })
	failure = &assistant.Error{Code: assistant.Quota}
	go l.MakeNoise(t.Context(), "bruit de train") // takes the place of the other
	eventually(t, "why it cannot", func() bool { return view().Code == string(assistant.Quota) && stopped.Load() == 2 })
	l.StopNoise()
	eventually(t, "the end of the failure", func() bool { return view().Status == "" })
}
