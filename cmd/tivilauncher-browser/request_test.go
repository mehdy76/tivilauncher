package main

import "testing"

func TestParse(t *testing.T) {
	r, err := parse([]string{"--url", "https://example.com/", "--theme", "oled", "--local", "--extension", `C:\x`})
	if err != nil || r.url != "https://example.com/" || r.theme != "oled" || r.language != "fr" || r.local || r.extension != "" {
		t.Errorf("%+v, %v", r, err) // the last ones need --windowed
	}
	for _, address := range []string{"", "example.com", "file:///C:/Windows/win.ini", "javascript:alert(1)", "http://localhost:8443/", "http://[::1]/", "edge://settings"} {
		if _, err := parse([]string{"--url=" + address}); err == nil {
			t.Errorf("accepted %q", address)
		}
	}
}

func TestAllowed(t *testing.T) {
	var r request
	for address, want := range map[string][2]bool{ // in the window, in a frame
		"https://example.com/a?b":       {true, true},
		"http://192.168.1.10/":          {true, true},
		"about:blank":                   {false, true},
		"data:text/html,hello":          {false, true},
		"file:///C:/":                   {},
		"calculator:":                   {},
		"ms-settings:":                  {},
		"http://127.0.0.1:11434/":       {},
		"http://wails.localhost/do":     {},
		"https://LOCALHOST./":           {},
		"http://%zz/":                   {},
		"view-source:https://x.com/":    {},
		"https://user:pass@127.0.0.1/x": {},
	} {
		if got := [2]bool{r.allowed(address, false), r.allowed(address, true)}; got != want {
			t.Errorf("%s: %v", address, got)
		}
	}
}

func TestPrivate(t *testing.T) {
	var r request
	for address, want := range map[string]bool{
		"https://example.com/":              false,
		"data:image/png;base64,AAAA":        false,
		"http://localhost:11434/api/tags":   true,
		"ws://127.0.0.1:9222/":              true,
		"wss://[::1]/":                      true,
		"https://192.168.1.20:8443/pair":    true, // the phones of the launcher
		"https://example.com:443/?u=:8443/": false,
	} {
		if got := r.private(address); got != want {
			t.Errorf("%s: %v", address, got)
		}
	}
}
