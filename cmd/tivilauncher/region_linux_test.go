package main

import "testing"

func TestRegion(t *testing.T) {
	for _, c := range []struct{ all, lang, want string }{
		{"", "fr_FR.UTF-8", "FR"},
		{"fr_CA.UTF-8", "en_US.UTF-8", "CA"},
		{"", "ca_ES@valencia", "ES"},
		{"", "C.UTF-8", ""},
		{"C", "fr_FR.UTF-8", ""},
		{"", "", ""},
	} {
		t.Setenv("LC_ALL", c.all)
		t.Setenv("LC_MESSAGES", "")
		t.Setenv("LANG", c.lang)
		if got := region(); got != c.want {
			t.Errorf("LC_ALL=%q LANG=%q: %q, want %q", c.all, c.lang, got, c.want)
		}
	}
}
