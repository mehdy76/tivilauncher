package blocker

import "testing"

func TestBlocks(t *testing.T) {
	const page = "https://www.example.fr/article"
	for address, want := range map[string]bool{
		"https://securepubads.g.doubleclick.net/tag/js/gpt.js": true,
		"https://doubleclick.net/":                             true,
		"http://DoubleClick.net:80/x":                          true,
		"https://notdoubleclick.net/":                          false,
		"https://doubleclick.net.example.fr/":                  false,
		"https://www.example.fr/app.js":                        false,
		"https://www.example.fr/ads.js":                        false, // its own
		"https://cdn.other.com/js/ads.js?v=1":                  true,
		"https://cdn.other.com/loads.js":                       false,
		"https://cdn.other.com/search?q=/prebid":               false,
		"https://fr.wikipedia.org/wiki/Lyon":                   false,
		"https://evil@doubleclick.net/":                        true,
		"data:text/plain,doubleclick.net":                      false,
		"":                                                     false,
	} {
		if got := Default().Blocks(address, page); got != want {
			t.Errorf("%s: %v", address, got)
		}
	}
	if Default().Blocks("https://static.criteo.com/a.js", "https://www.criteo.com/") {
		t.Error("a site of the list cannot load itself")
	}
}

func TestParse(t *testing.T) {
	l := Parse("# a list\n0.0.0.0 ads.fr # here\n127.0.0.1 localhost\n0.0.0.0 0.0.0.0\n\nTracker.com\n")
	if len(l.hosts) != 2 || l.find("a.b.ads.fr") != "ads.fr" || l.find("tracker.com") == "" || l.find("fr") != "" {
		t.Errorf("read %v", l.hosts)
	}
	if len(Default().hosts) < 200 {
		t.Errorf("only %d names", len(Default().hosts))
	}
	for name := range Default().hosts {
		for _, needed := range []string{"google.com", "facebook.com", "arte.tv", "wikipedia.org", "consensu.org", "youtube.com", "akamaized.net", "cloudfront.net"} {
			if below(needed, name) {
				t.Errorf("%s is blocked", needed)
			}
		}
	}
}

func BenchmarkBlocks(b *testing.B) {
	list := Default()
	for b.Loop() {
		list.Blocks("https://a1.cdn.images.example.com/static/2026/12/some/long/path/to/a/picture.webp?width=1200", "https://www.example.com/")
	}
}
