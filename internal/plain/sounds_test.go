package plain

import "testing"

func TestSounds(t *testing.T) {
	for _, same := range [][]string{
		{"skizi", "Squeezie", "SQUEEZIE !"},
		{"zerator", "ZeratoR", "zera tor", "Zérator"},
		{"Jelifin", "Jellyfin"},
		{"mister vi", "Mister V"},
		{"siprien", "Cyprien"},
		{"chou", "shoo"},
		{"Beau", "bo"},
		{"Philippe", "filip"},
		{"Wankil", "ouankil"},
		{"Guy", "gui"},
	} {
		for _, text := range same[1:] {
			if a, b := Sounds(same[0]), Sounds(text); a != b {
				t.Errorf("%q sounds %q, %q sounds %q", same[0], a, text, b)
			}
		}
	}
	for _, pair := range [][2]string{
		{"Squeezie", "Skyzoo"},
		{"Domingo", "Mingo"},
		{"chat", "cat"},
		{"N1", "N11"},
		{"Gotaga", "Jotaga"},
	} {
		if a, b := Sounds(pair[0]), Sounds(pair[1]); a == b {
			t.Errorf("%q and %q both sound %q", pair[0], pair[1], a)
		}
	}
	for text, want := range map[string]string{"": "", "?!": "", "e": "e", "h": ""} {
		if got := Sounds(text); got != want {
			t.Errorf("%q sounds %q", text, got)
		}
	}
}
