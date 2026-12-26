package plain

import (
	"slices"
	"testing"
)

func TestLetters(t *testing.T) {
	if got := Letters("L'ÉTÉ, Œuvre n°2"); got != "l'ete, oeuvre n°2" {
		t.Errorf("got %q", got)
	}
}

func TestWords(t *testing.T) {
	for text, want := range map[string][]string{
		"":                        nil,
		" ?! ":                    nil,
		"L'Été à Zürich (2/3)...": {"l", "ete", "a", "zurich", "2", "3"},
		"ZeratoR":                 {"zerator"},
		"e\u0301te":               {"e\u0301te"}, // one word, even with its accent apart
	} {
		if got := Words(text); !slices.Equal(got, want) {
			t.Errorf("%q gave %q", text, got)
		}
	}
}
