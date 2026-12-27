package browser

import (
	"strings"
	"testing"
	"time"
)

func TestFavourites(t *testing.T) {
	var k Kept
	add := func(s Site) {
		t.Helper()
		if err := k.Put(s); err != nil {
			t.Fatal(err)
		}
	}
	add(Site{URL: "https://www.arte.tv/fr/", Name: "  Arte\n TV ", Image: imageStart + "AAAA"})
	add(Site{URL: "https://a.fr/"})
	add(Site{URL: "http://arte.tv/fr", Name: "Arte"}) // the same page
	if len(k.Sites) != 2 || k.Sites[0].Name != "Arte" || k.Sites[0].Image == "" || k.Sites[1].Name != "a.fr" {
		t.Errorf("sites = %+v", k.Sites)
	}
	for _, address := range []string{"file:///c:/", "http://127.0.0.1/", "x"} {
		if k.Put(Site{URL: address}) == nil {
			t.Errorf("kept %s", address)
		}
	}
	seen := time.Now().Add(-time.Hour)
	recent := []Page{{URL: "https://a.fr", At: seen}, {URL: "https://b.fr", At: seen}, {URL: "https://c.fr", At: seen}}
	k.Drop("https://b.fr", recent)
	if got := k.Shown(recent); len(got) != 1 || got[0].URL != "https://c.fr" {
		t.Errorf("recent = %+v", got)
	}
	recent[1].At = time.Now().Add(time.Second) // seen again
	k.Drop("https://a.fr/", recent)
	if got := k.Shown(recent); len(got) != 2 || len(k.Sites) != 1 {
		t.Errorf("recent = %+v, sites = %+v", got, k.Sites)
	}
	dir := t.TempDir()
	if err := k.Save(dir); err != nil {
		t.Fatal(err)
	}
	if again, err := LoadKept(dir); err != nil || len(again.Sites) != 1 || len(again.Forgotten) != 2 {
		t.Errorf("read %+v, %v", again, err)
	}
}

func TestPages(t *testing.T) {
	var p Pages
	for i := range 20 {
		p.See(Page{URL: "https://a.fr/" + strings.Repeat("x", i), Name: strings.Repeat("é", 100)})
	}
	p.See(Page{URL: "https://a.fr/" + strings.Repeat("x", 15)})
	if len(p.Recent) != maxRecent || p.Recent[0].Name != "a.fr" || len([]rune(p.Recent[1].Name)) != maxName {
		t.Errorf("recent = %+v", p.Recent)
	}
	p.Ask(Order{Do: Keep}, 0)
	p.Ask(Order{Do: Pin}, 0)
	first := p.Orders[0].Number
	if len(p.Orders) != 2 || p.Orders[1].Number <= first {
		t.Errorf("orders = %+v", p.Orders)
	}
	if p.Ask(Order{Do: Forget}, first); len(p.Orders) != 2 || p.Orders[0].Do != Pin {
		t.Errorf("orders = %+v", p.Orders)
	}
	p.Recent = append([]Page{{URL: "javascript:alert(1)"}, {URL: "https://b.fr", Name: "a\u202eb", Image: "https://evil.com/x.png"}}, p.Recent[:2]...)
	dir := t.TempDir()
	if err := p.Save(dir); err != nil {
		t.Fatal(err)
	}
	again, err := LoadPages(dir)
	if err != nil || len(again.Recent) != 3 || again.Recent[0].Image != "" || again.Recent[0].Name != "a b" {
		t.Errorf("read %+v, %v", again.Recent, err)
	}
	if empty, err := LoadPages(t.TempDir()); err != nil || len(empty.Recent) != 0 {
		t.Error(empty, err)
	}
}
