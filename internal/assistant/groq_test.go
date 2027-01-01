package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestGroqErrors(t *testing.T) {
	for _, test := range []struct {
		status int
		left   string // requests, today
		body   string
		want   Code
	}{
		{401, "", `{"message":"Invalid API Key ` + fakeKey + `","type":"invalid_request_error","code":"invalid_api_key"}`, KeyRefused},
		{403, "", `{"message":"no"}`, KeyRefused},
		{404, "", `{"message":"no such model","code":"model_not_found"}`, ModelMissing},
		{400, "", `{"message":"gone","code":"model_decommissioned"}`, ModelMissing},
		{429, "12", `{"message":"Rate limit reached on tokens per minute (TPM)","code":"rate_limit_exceeded"}`, RateLimited},
		{429, "12", `{"message":"Rate limit reached on tokens per day (TPD)","code":"rate_limit_exceeded"}`, Quota},
		{429, "0", `{"message":"slow down"}`, Quota},
		{413, "", `{"message":"too large"}`, RateLimited},
		{498, "", `{}`, RateLimited},
		{503, "", `{}`, RateLimited},
		{500, "", `{"message":"` + fakeKey + `"}`, Failed},
	} {
		g := groq(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("X-Ratelimit-Remaining-Requests", test.left)
			w.WriteHeader(test.status)
			send(w, `{"error":`+test.body+`}`)
		})
		if got := g.Status(t.Context()); got != test.want {
			t.Errorf("status %d: %s instead of %s", test.status, got, test.want)
		}
		_, err := g.Ask(t.Context(), Question{Text: "?"}, nil)
		if CodeOf(err) != test.want || strings.Contains(fmt.Sprintf("%v %#v", err, errors.Unwrap(err)), fakeKey) {
			t.Errorf("status %d: %v", test.status, err)
		}
	}

	if got := NewGroq(" ", "").Status(t.Context()); got != KeyMissing {
		t.Error(got)
	}
	if _, err := NewGroq(" ", "").Ask(t.Context(), Question{Text: "?"}, nil); CodeOf(err) != KeyMissing {
		t.Error(err)
	}
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	g := NewGroq(fakeKey, "")
	g.base = gone.URL
	if _, err := g.Ask(t.Context(), Question{Text: "?"}, nil); CodeOf(err) != Offline {
		t.Error(err)
	}
	if s := fmt.Sprintf("%v %+v %#v", g, *g, g); strings.Contains(s, fakeKey) {
		t.Error("the key shows:", s)
	}
}

func TestGroqStatus(t *testing.T) {
	g := groq(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" || r.Header.Get("Authorization") != "Bearer "+fakeKey {
			w.WriteHeader(http.StatusTeapot)
		}
		send(w, `{"object":"list","data":[{"id":"other"},{"id":"`+DefaultGroqModel+`"}]}`)
	})
	if got := g.Status(t.Context()); got != Ready {
		t.Error(got)
	}
	g.model = "absent"
	if got := g.Status(t.Context()); got != ModelMissing {
		t.Error(got)
	}
}

// Each family refuses the parameters of the other.
func TestGroqReasoning(t *testing.T) {
	for model, want := range map[string]string{
		"openai/gpt-oss-20b": "low <nil> false", "qwen/qwen3.8-27b": "none hidden <nil>", "other/model": "<nil> <nil> <nil>",
	} {
		got := ""
		g := groq(t, func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			got = fmt.Sprint(body["reasoning_effort"], " ", body["reasoning_format"], " ", body["include_reasoning"])
			send(w, groqBody("stop", "ok"))
		})
		g.model = model
		if _, err := g.Ask(t.Context(), Question{Text: "?"}, nil); err != nil || got != want {
			t.Errorf("%s: %q, %v", model, got, err)
		}
	}
}

func TestGroqAsksAgainAfterABadCall(t *testing.T) {
	const bad = `{"error":{"message":"Failed to call a function","code":"tool_use_failed"}}`
	for _, inStream := range []bool{false, true} {
		for failures, want := range map[int]Code{1: Ready, 2: Failed} {
			asked := 0
			g := groq(t, func(w http.ResponseWriter, _ *http.Request) {
				asked++
				switch {
				case asked > failures:
					send(w, groqBody("stop", "ok"))
				case inStream:
					send(w, "data: "+bad+"\n\n")
				default:
					w.WriteHeader(http.StatusBadRequest)
					send(w, bad)
				}
			})
			if _, err := g.Ask(t.Context(), Question{Text: "?"}, nil); CodeOf(err) != want || asked != 2 {
				t.Errorf("%d failures: %v after %d", failures, err, asked)
			}
		}
	}
}

func TestOllamaStandsInForGroq(t *testing.T) {
	for _, test := range []struct {
		code   Code
		ollama []Code // its status
		broken bool   // Ollama fails as well
		stands bool
		starts int
	}{
		{code: Quota, stands: true},
		{code: RateLimited, stands: true},
		{code: Offline, stands: true},
		{code: Quota, ollama: []Code{NotRunning, Ready}, stands: true, starts: 1},
		{code: Quota, ollama: []Code{NotInstalled}},
		{code: Quota, ollama: []Code{ModelMissing}},
		{code: Quota, broken: true},
		{code: KeyRefused}, // to be repaired, not hidden
		{code: Failed},
	} {
		local := &fake{status: test.ollama}
		if test.broken {
			local.ask = func(_ context.Context, _ Question, onText func(string)) (Answer, error) {
				onText("half")
				return Answer{Text: "half"}, &Error{Code: Timeout}
			}
		}
		remote := &fake{ask: func(context.Context, Question, func(string)) (Answer, error) {
			return Answer{}, &Error{Code: test.code}
		}}
		s := newTestSession(nil, nil)
		s.settings = func() Settings { return Settings{Engine: engineGroq, Model: "local:1b"} }
		s.key = func(engine string) string { return "key of " + engine }
		s.engine = func(settings Settings, key string) (Engine, error) {
			if settings.Engine != engineGroq {
				if key != "" {
					t.Error("Ollama was given a key")
				}
				return local, nil
			}
			if key != "key of groq" {
				t.Errorf("key %q", key)
			}
			return remote, nil
		}
		started, boxes := 0, 0
		s.start = func(string) error { started++; return nil }
		s.Tools = func(string, string) Toolbox { boxes++; return nil }
		put(t, s, "one")
		state := idle(t, s)
		want := State{Turns: []Exchange{{Question: "one"}}, Code: test.code}
		if test.stands {
			want = State{Turns: []Exchange{{"one", "answer to one", false}}, StandIn: "local:1b"}
		}
		if !slices.Equal(state.Turns, want.Turns) || state.Code != want.Code || state.StandIn != want.StandIn || state.Engine != engineGroq || started != test.starts {
			t.Errorf("%+v: %+v, started %d", test, state, started)
		}
		if test.stands && boxes != 2 {
			t.Errorf("%+v: %d toolboxes", test, boxes)
		}
		remote.ask = nil
		put(t, s, "two")
		if state := idle(t, s); state.StandIn != "" || state.Code != "" {
			t.Errorf("Groq is back: %+v", state)
		}
	}
}

func TestGroqWrites(t *testing.T) {
	var asked map[string]any
	answer := `{"choices":[{"message":{"role":"assistant","content":"{\"title\":\"Vache\"}"}}]}`
	g := groq(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&asked)
		send(w, answer)
	})
	g.model = "qwen/other" // which cannot
	got, err := g.Write(t.Context(), "Be a cow.", "bruit de vache", "noise", map[string]any{"type": "object"})
	if err != nil || string(got) != `{"title":"Vache"}` {
		t.Errorf("%s, %v", got, err)
	}
	format, _ := asked["response_format"].(map[string]any)
	if asked["model"] != DefaultGroqModel || format["type"] != "json_schema" {
		t.Errorf("asked %v", asked)
	}
	for _, answer = range []string{`{}`, `no`} {
		if _, err := g.Write(t.Context(), "", "x", "noise", nil); CodeOf(err) != Failed {
			t.Errorf("%s: %v", answer, err)
		}
	}
	if _, err := NewGroq("", "").Write(t.Context(), "", "x", "noise", nil); CodeOf(err) != KeyMissing {
		t.Error(err)
	}
}
