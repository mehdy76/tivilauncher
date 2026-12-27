package browser

import "testing"

func TestAddress(t *testing.T) {
	for text, want := range map[string]string{ //nolint:gosec // no real password
		"":                             "",
		"   ":                          "",
		"https://www.arte.tv/fr/":      "https://www.arte.tv/fr/",
		"http://example.com":           "http://example.com",
		"arte.tv":                      "https://arte.tv",
		" fr.wikipedia.org/wiki/Lyon ": "https://fr.wikipedia.org/wiki/Lyon",
		"example.com:8080/a?b=c":       "https://example.com:8080/a?b=c",
		"élysée.fr":                    "https://élysée.fr",
		"192.168.1.1":                  "http://192.168.1.1",
		"192.168.1.1:8096/web":         "http://192.168.1.1:8096/web",
		"météo lyon":                   "https://duckduckgo.com/?q=m%C3%A9t%C3%A9o+lyon",
		"quel est le n.1 ?":            "https://duckduckgo.com/?q=quel+est+le+n.1+%3F",
		"arte":                         "https://duckduckgo.com/?q=arte",
		"3.14":                         "https://duckduckgo.com/?q=3.14",
		"javascript:alert(1)":          "https://duckduckgo.com/?q=javascript%3Aalert%281%29",
		"file:///c:/windows":           "https://duckduckgo.com/?q=file%3A%2F%2F%2Fc%3A%2Fwindows",
		"http://localhost:8443":        "https://duckduckgo.com/?q=http%3A%2F%2Flocalhost%3A8443",
		"https://me:secret@evil.com/":  "https://duckduckgo.com/?q=https%3A%2F%2Fme%3Asecret%40evil.com%2F",
	} {
		if got := Address(text, ""); got != want {
			t.Errorf("%q: %s, want %s", text, got, want)
		}
	}
	if got := Address("arte", "qwant"); got != "https://www.qwant.com/?q=arte" {
		t.Error(got)
	}
	if got := Address("arte", "nobody"); got != "https://duckduckgo.com/?q=arte" {
		t.Error(got)
	}
}

func TestThisPC(t *testing.T) {
	for _, host := range []string{"localhost", "LOCALHOST.", "a.localhost", "127.0.0.1", "127.9.9.9", "[::1]", "::1", "0.0.0.0", "::ffff:127.0.0.1"} {
		if !ThisPC(host) {
			t.Errorf("%s is this PC", host)
		}
	}
	for _, host := range []string{"localhost.com", "192.168.1.1", "arte.tv", ""} {
		if ThisPC(host) {
			t.Errorf("%s is not this PC", host)
		}
	}
	for _, address := range []string{"file:///C:/x", "about:blank", "wails://x", "https://", "ftp://a.fr", "//a.fr"} {
		if ValidSite(address) {
			t.Errorf("%s may open", address)
		}
	}
}

func TestHost(t *testing.T) {
	if got := Host("https://www.Arte.tv:443/fr"); got != "arte.tv" {
		t.Error(got)
	}
	a, b := Hue("https://www.arte.tv/fr"), Hue("http://arte.tv")
	if a != 91 || b != 91 { // the same as in frontend/src/screens/browser.test.ts
		t.Error(a, b)
	}
}
