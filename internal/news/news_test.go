package news

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

func read1(t *testing.T, body string) document {
	t.Helper()
	base, _ := url.Parse("https://news.example.com/feed/rss.xml")
	doc, err := parse([]byte(body), "", base, "", now)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestRSS(t *testing.T) {
	doc := read1(t, `<?xml version="1.0"?><rss version="2.0" xmlns:media="http://search.yahoo.com/mrss/" xmlns:content="http://purl.org/rss/1.0/modules/content/">
<channel><title>Le Journal</title><image><title>Logo</title><url>https://x.example.com/logo.png</url></image>
<item><title>L&#39;&eacute;t&amp;eacute; arrive</title><link>/a?utm_source=rss</link>
<media:title>Not this one</media:title>
<description><![CDATA[<p>Il fait <b>beau</b>.</p><script>alert(1)</script><p>Vraiment &amp; partout. Lire la suite</p>]]></description>
<media:thumbnail url="https://img.example.com/small.jpg" width="90"/>
<media:content url="https://img.example.com/large.jpg?a=1&amp;#038;b=2" type="image/jpeg" width="1200"/>
<pubDate>Sat, 26 Dec 2026 20:58:13 GMT</pubDate></item>
<item><title>Sans lien</title></item>
<item><title>Dans le futur</title><guid>https://news.example.com/b</guid><pubDate>Fri, 1 Jan 2027 10:00:00 +0100</pubDate>
<content:encoded><![CDATA[<img src="https://stats.example.com/pixel.gif"><img src='/photo.jpg'> Texte]]></content:encoded></item>
<item><title>Local</title><link>http://192.168.1.1/reboot</link></item>
<item><title>Script</title><link>javascript:alert(1)</link></item>
</channel></rss>`)
	if doc.title != "Le Journal" || len(doc.items) != 2 {
		t.Fatalf("got %q with %+v", doc.title, doc.items)
	}
	a, b := doc.items[0], doc.items[1]
	want := item{
		Title: "L'été arrive", Summary: "Il fait beau. Vraiment & partout.", URL: "https://news.example.com/a?utm_source=rss",
		Image: "https://img.example.com/large.jpg?a=1&b=2", Published: time.Date(2026, 12, 26, 20, 58, 13, 0, time.UTC), Seen: now,
	}
	if a != want {
		t.Errorf("got %+v\nwant %+v", a, want)
	}
	if !b.Published.Equal(now) || b.Image != "https://news.example.com/photo.jpg" || b.Summary != "Texte" {
		t.Errorf("got %+v", b)
	}
}

func TestAtomAndRDF(t *testing.T) {
	atom := read1(t, `<feed xmlns="http://www.w3.org/2005/Atom"><title>Atom</title>
<entry><title type="html">Un &lt;em&gt;titre&lt;/em&gt;</title><link rel="self" href="https://x.example.com/self"/><link rel="alternate" href="https://x.example.com/a"/>
<content type="xhtml"><div xmlns="http://www.w3.org/1999/xhtml"><p>Un <img src="https://x.example.com/i.png"/>texte</p></div></content>
<updated>2026-12-25T10:00:00+01:00</updated></entry></feed>`)
	if len(atom.items) != 1 || atom.title != "Atom" {
		t.Fatalf("got %+v", atom)
	}
	if it := atom.items[0]; it.Title != "Un titre" || it.URL != "https://x.example.com/a" || it.Summary != "Un texte" ||
		it.Image != "https://x.example.com/i.png" || it.Published.Hour() != 9 {
		t.Errorf("got %+v", it)
	}
	rdf := read1(t, `<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#" xmlns="http://purl.org/rss/1.0/" xmlns:dc="http://purl.org/dc/elements/1.1/">
<channel><title>Vieux</title></channel><item rdf:about="https://x.example.com/1"><title>Un</title><link>https://x.example.com/1</link><dc:date>2026-12-24T08:00:00Z</dc:date>
<enclosure url="https://x.example.com/e.jpg" type="image/jpeg"/></item></rdf:RDF>`)
	if rdf.title != "Vieux" || len(rdf.items) != 1 || rdf.items[0].Image == "" || rdf.items[0].Published.Day() != 24 {
		t.Errorf("got %+v", rdf)
	}
	if _, err := parse([]byte("<!doctype html><html></html>"), "", &url.URL{}, "", now); !errors.Is(err, errNotFeed) {
		t.Errorf("a page: %v", err)
	}
	broken := read1(t, `<rss><channel><item><title>Entier</title><link>https://x.example.com/1</link></item><item><title>Coup`)
	if len(broken.items) != 1 {
		t.Errorf("broken: %+v", broken)
	}
}

func TestCharsets(t *testing.T) {
	latin := "<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><rss><channel><item><title>\xc9t\xe9 \x96 l\x92\x01an</title><link>https://x.example.com/1</link></item></channel></rss>"
	if got := read1(t, latin).items[0].Title; got != "Été – l’an" {
		t.Errorf("got %q", got)
	}
	if got := string(toUTF8([]byte("\xef\xbb\xbfdé"), "text/xml; charset=windows-1252")); got != "dé" {
		t.Errorf("got %q", got)
	}
	if got := string(toUTF8([]byte("d\xe9"), "")); got != "dé" {
		t.Errorf("got %q", got)
	}
}

func TestDates(t *testing.T) {
	want := time.Date(2026, 12, 5, 9, 30, 0, 0, time.UTC)
	for _, s := range []string{
		"Sat, 05 Dec 2026 09:30:00 GMT", "Sat, 5 Dec 2026 10:30:00 +0100", "05 Dec 2026 09:30 UT", "2026-12-05T09:30:00Z",
		"2026-12-05T10:30:00.000+01:00", "2026-12-05 09:30:00", "sam., 05 déc. 2026 10:30:00 CET", "samedi 5 décembre 2026 09:30",
		"Sat, 05 December 2026 09:30:00 +00:00", "Sat,  05 Dec 26 04:30:00 EST", "Dec 5, 2026 09:30:00 +0000",
	} {
		if got := parseDate(s); !got.Equal(want) {
			t.Errorf("%q: %v", s, got)
		}
	}
	for _, s := range []string{"", "yesterday", "32 Dec 2026", "Sat"} {
		if got := parseDate(s); !got.IsZero() {
			t.Errorf("%q: %v", s, got)
		}
	}
}

func TestAddresses(t *testing.T) {
	for ip, want := range map[string]bool{
		"93.184.216.34": true, "2606:2800:220:1::1": true, "127.0.0.1": false, "10.0.0.1": false, "192.168.1.1": false,
		"169.254.169.254": false, "100.64.0.1": false, "::1": false, "fe80::1": false, "fd00::1": false, "::ffff:127.0.0.1": false, "0.0.0.0": false,
	} {
		if got := public(netip.MustParseAddr(ip)); got != want {
			t.Errorf("%s: %v", ip, got)
		}
	}
	for host, want := range map[string]bool{"example.com": true, "localhost": false, "nas": false, "box.local": false, "127.1": false, "a.localhost.": false} {
		if got := publicHost(host); got != want {
			t.Errorf("%s: %v", host, got)
		}
	}
	a, b := canonical("https://www.example.com/a/?utm_medium=x&id=2&at_campaign=y#top"), canonical("http://example.com/a?id=2")
	if a != b {
		t.Errorf("%q != %q", a, b)
	}
}

func rss(titles ...string) string {
	var out strings.Builder
	out.WriteString("<rss><channel><title>Chez moi</title>")
	for i, title := range titles {
		fmt.Fprintf(&out, "<item><title>%s</title><link>/%d-%s</link><pubDate>2026-12-26T%02d:00:00Z</pubDate></item>", title, i, url.PathEscape(title), 20-i)
	}
	out.WriteString("</channel></rss>")
	return out.String()
}

// home is a server of the home network, and a service that may read it.
func home(t *testing.T, handler http.HandlerFunc) (*Service, *httptest.Server, string) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	file := filepath.Join(t.TempDir(), "news.json")
	s := New(nil, file, nil, nil)
	s.now = func() time.Time { return now }
	return s, server, file
}

func TestRefreshKeepsWhatWorks(t *testing.T) {
	var down, unchanged atomic.Bool
	s, server, file := home(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/broken" || down.Load():
			http.Error(w, "no", http.StatusInternalServerError)
		case r.Header.Get("If-None-Match") == `"1"`:
			unchanged.Store(true)
			w.WriteHeader(http.StatusNotModified)
		default:
			w.Header().Set("ETag", `"1"`)
			fmt.Fprint(w, rss("Premier titre", "Second titre"))
		}
	})
	if s.State().Status != StatusEmpty {
		t.Fatal("nothing is chosen yet")
	}
	good := Custom{Name: "Bon", URL: server.URL + "/good", Local: true}
	s.Choose(&[]string{}, []Custom{good, {Name: "Cassé", URL: server.URL + "/broken", Local: true}})
	if got := s.State().Status; got != StatusLoading {
		t.Fatal(got)
	}
	if !s.refresh(context.Background()) {
		t.Fatal("nothing answered")
	}
	state := s.State()
	if state.Status != StatusReady || len(state.Articles) != 2 || state.Articles[0].Name != "Bon" || state.Updated == "" {
		t.Fatalf("got %+v", state)
	}
	if lines := Headlines(state, 1); len(lines) != 1 || lines[0] != "Bon : Premier titre" {
		t.Errorf("headlines: %q", lines)
	}
	if !s.refresh(context.Background()) || !unchanged.Load() || len(s.State().Articles) != 2 {
		t.Error("an unchanged feed must be kept")
	}
	down.Store(true)
	if s.refresh(context.Background()) || s.State().Status != StatusOffline || len(s.State().Articles) != 2 {
		t.Errorf("got %+v", s.State())
	}
	// The next start shows them at once.
	next := New(nil, file, nil, nil)
	next.Choose(&[]string{}, []Custom{good})
	if got := next.State(); got.Status != StatusReady || len(got.Articles) != 2 {
		t.Errorf("from the cache: %+v", got)
	}
	// A source switched off disappears at once.
	good.Off = true
	next.Choose(&[]string{}, []Custom{good})
	if got := next.State(); got.Status != StatusEmpty || len(got.Articles) != 0 {
		t.Errorf("switched off: %+v", got)
	}
}

func TestDuplicates(t *testing.T) {
	s := New(nil, "", nil, nil)
	at := func(hour int, title, address, image string) item {
		return item{Title: title, URL: address, Image: image, Published: time.Date(2026, 12, 26, hour, 0, 0, 0, time.UTC)}
	}
	a, b := Custom{Name: "A", URL: "https://a.example.com/rss"}, Custom{Name: "B", URL: "https://b.example.com/rss"}
	s.data[a.ID()] = feedData{URL: a.URL, Items: []item{
		at(10, "Le nouveau tramway de la ville ouvre enfin ses portes", "https://a.example.com/1", ""),
		at(9, "Une autre chose", "https://a.example.com/2?utm_source=x", ""),
	}}
	s.data[b.ID()] = feedData{URL: b.URL, Items: []item{
		at(8, "Le nouveau tramway de la ville ouvre enfin ses portes !", "https://b.example.com/1", "https://b.example.com/i.jpg"),
		at(7, "Reprise ailleurs", "http://www.a.example.com/2", ""),
		at(6, "Encore une chose", "https://b.example.com/3", ""),
	}}
	s.Choose(&[]string{}, []Custom{a, b})
	got := s.State().Articles
	if len(got) != 3 || got[0].Image != "https://b.example.com/i.jpg" || got[0].Name != "A" || got[2].Title != "Encore une chose" {
		t.Errorf("got %+v", got)
	}
}

func TestEverySourceShows(t *testing.T) {
	s := New(nil, "", nil, nil)
	var custom []Custom
	for _, name := range []string{"busy", "quiet"} {
		c := Custom{Name: name, URL: "https://" + name + ".example.com/"}
		custom = append(custom, c)
		count, day := 200, 26
		if name == "quiet" {
			count, day = 3, 1
		}
		var items []item
		for i := range count {
			items = append(items, item{Title: fmt.Sprint(name, i), URL: fmt.Sprint(c.URL, i), Published: time.Date(2026, 12, day, 0, i, 0, 0, time.UTC)})
		}
		s.data[c.ID()] = feedData{URL: c.URL, Items: items}
	}
	s.Choose(&[]string{}, custom)
	got := s.State().Articles
	if len(got) != maxShown || got[len(got)-1].Name != "quiet" {
		t.Errorf("%d articles, the last of %s", len(got), got[len(got)-1].Name)
	}
}

func TestAdd(t *testing.T) {
	// Another machine of the home, that a page must not lead to.
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, rss("Secret")) }))
	defer other.Close()
	s, server, _ := home(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/site":
			fmt.Fprint(w, `<html><head><link rel="alternate" type="application/rss+xml" title="Flux" href="/flux"></head></html>`)
		case "/flux":
			fmt.Fprint(w, rss("Un titre"))
		case "/away":
			http.Redirect(w, r, other.URL, http.StatusFound)
		case "/pointing":
			fmt.Fprintf(w, `<link rel="alternate" type="application/atom+xml" href="%s">`, other.URL)
		default:
			fmt.Fprint(w, "<html></html>")
		}
	})
	s.Choose(nil, nil)
	ctx := context.Background()
	added, err := s.Add(ctx, server.URL+"/site")
	if err != nil || added.Name != "Chez moi" || added.URL != server.URL+"/flux" || !added.Local {
		t.Fatalf("got %+v, %v", added, err)
	}
	s.Choose(&[]string{}, []Custom{added})
	if got := s.State().Articles; len(got) != 1 {
		t.Errorf("what was read to add it shows at once: %+v", got)
	}
	for address, want := range map[string]error{
		server.URL + "/flux":         ErrKnown,
		"www.lemonde.fr/rss/une.xml": ErrKnown,
		server.URL + "/nothing":      ErrNone,
		server.URL + "/pointing":     ErrNone,
		server.URL + "/away":         ErrUnreachable,
		"file:///c:/windows":         ErrInvalid,
		"two words":                  ErrInvalid,
		"nothing":                    ErrInvalid,
	} {
		if _, err := s.Add(ctx, address); !errors.Is(err, want) {
			t.Errorf("%s: %v, not %v", address, err, want)
		}
	}
}

func TestCatalogue(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range catalogue {
		if seen[c.ID] || c.Name == "" || c.Topic == "" || web(c.url, nil) == "" {
			t.Errorf("%+v", c)
		}
		seen[c.ID] = true
	}
	if n := len(DefaultSources()); n < 5 || n > 6 {
		t.Errorf("%d by default", n)
	}
}

func TestRunWaitsForTheNetwork(t *testing.T) {
	var online atomic.Bool
	var asked atomic.Int32
	s, server, _ := home(t, func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		fmt.Fprint(w, rss("Un titre"))
	})
	s.online, s.tick, s.now = online.Load, time.Millisecond, time.Now
	s.Choose(&[]string{}, []Custom{{Name: "A", URL: server.URL, Local: true}})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); s.Run(ctx) }()
	wait := func(what func() bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); !what(); time.Sleep(time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("nothing happened")
			}
		}
	}
	wait(func() bool { return s.State().Status == StatusOffline })
	if asked.Load() != 0 {
		t.Error("asked without a network")
	}
	online.Store(true)
	wait(func() bool { return s.State().Status == StatusReady })
	time.Sleep(20 * time.Millisecond)
	if asked.Load() != 1 {
		t.Errorf("asked %d times", asked.Load())
	}
	s.Refresh()
	wait(func() bool { return asked.Load() == 2 })
	cancel()
	<-done
}
