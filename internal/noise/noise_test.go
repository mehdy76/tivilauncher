package noise

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

const cow = `{"title":" Vache  qui parle ","word":"MEUH","emojis":["cow","🐮","🐄"],"move":"dance","hue":-10,"echo":0.3,"layers":[
	{"wave":"saw","start":0,"length":1.8,"pitch":[130,165,120],"loud":[0,1,0],"vowels":["m","ou","x"],"low":20,"high":12000,"wobble":0.3,"speed":5,"tremble":0,"rough":0.3,"times":1,"every":0},
	{"wave":"noise","start":0,"length":1.8,"pitch":[],"loud":[0,0.1,0],"vowels":[],"low":0,"high":1500,"wobble":0,"speed":0,"tremble":0,"rough":0,"times":0,"every":0}]}`

func TestRead(t *testing.T) {
	r, err := Read([]byte(cow))
	if err != nil {
		t.Fatal(err)
	}
	if r.Title != "Vache qui parle" || r.Move != "bounce" || r.Hue != 350 || !slices.Equal(r.Emojis, []string{"🐮", "🐄"}) {
		t.Errorf("%+v", r)
	}
	if l := r.Layers[0]; !slices.Equal(l.Vowels, []string{"m", "ou"}) || r.Layers[1].Times != 1 || len(r.Layers[1].Pitch) != 1 {
		t.Errorf("%+v", r.Layers)
	}
	for _, bad := range []string{``, `no`, `{}`, `{"layers":[{"wave":"sine","loud":[0]}]}`} {
		if _, err := Read([]byte(bad)); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}

// Whatever a model writes, it must end soon and have only numbers.
func TestPlay(t *testing.T) {
	for _, wave := range append(slices.Clone(Waves), "unknown") {
		for _, l := range []Layer{
			{Wave: wave, Length: 1, Pitch: []float64{440}, Loud: []float64{1}, Times: 1},
			{Wave: wave, Start: -3, Length: 1e9, Pitch: []float64{-5, 1e12}, Loud: []float64{9}, Vowels: []string{"a"}, Low: 1e9, High: 1, Wobble: 99, Speed: 1e6, Tremble: 7, Rough: 7, Times: 1e9, Every: -1},
			{Wave: wave, Start: 100, Loud: []float64{1}},
		} {
			data, err := json.Marshal(Recipe{Echo: 5, Layers: []Layer{l}})
			if err != nil {
				t.Fatal(err)
			}
			r, err := Read(data)
			if err != nil {
				t.Fatal(err)
			}
			s := r.Play()
			if s.Seconds <= 0 || s.Seconds > maxSeconds+1 || int(binary.LittleEndian.Uint32(s.WAV[40:])) != len(s.WAV)-header {
				t.Errorf("%s: %v s", wave, s.Seconds)
			}
			if top := slices.Max(s.Levels); math.IsNaN(top) || top < 0.99 || top > 1 {
				t.Errorf("%s: the loudest level is %v", wave, top)
			}
		}
	}
}

func TestPictures(t *testing.T) {
	webp := "RIFF\x00\x00\x00\x00WEBPVP8 "
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		if r.URL.Path != "/1f404/512.webp" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(webp))
	}))
	defer server.Close()
	get := func(emojis ...string) Picture {
		p, err := Recipe{Emojis: emojis}.animated(t.Context(), server.Client(), server.URL+"/")
		if err != nil {
			t.Error(err)
		}
		return p
	}
	if p := get("🚪", "🐄"); p.Emoji != "🐄" || string(p.Data) != webp {
		t.Errorf("%+v", p)
	}
	if p := get("🚪"); p.Emoji != "🚪" || p.Data != nil {
		t.Errorf("%+v", p)
	}
	if p := get(); p.Emoji == "" {
		t.Error("nothing to show")
	}
	if !slices.Contains(asked, "/1f6aa_fe0f/512.webp") {
		t.Error(asked)
	}
	for emoji, want := range map[string]string{"🐄": "1f404", "🌪️": "1f32a_fe0f", "../x": "", "a": "", "": ""} {
		if got := code(emoji); got != want {
			t.Errorf("%q: %q", emoji, got)
		}
	}
}
