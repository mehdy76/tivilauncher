package speech

import (
	"slices"
	"testing"
)

func TestSplit(t *testing.T) {
	const text = "Oui. La tour Eiffel mesure 330 mètres. M. Eiffel l’a construite en 1889 !\n• Premier point\nEt la suite"
	want := []string{"Oui. La tour Eiffel mesure 330 mètres.", "M. Eiffel l’a construite en 1889 !", "• Premier point"}
	if got := split(text, false); !slices.Equal(got, want) {
		t.Errorf("still coming: %q", got)
	}
	if got := split(text, true); !slices.Equal(got, append(want, "Et la suite")) {
		t.Errorf("whole: %q", got)
	}
	for text, count := range map[string]int{"": 0, "…": 0, "Oui.": 1, "Il fait 3.5 degrés": 1, "Très bien. Oui.": 1} {
		if got := split(text, true); len(got) != count {
			t.Errorf("%q gives %q", text, got)
		}
	}
}

// What was already said must not change as the text grows.
func TestSplitIsStable(t *testing.T) {
	const text = "Oui. Paris est la capitale de la France. Elle compte 2,1 millions d’habitants ! Et puis ? Voilà tout."
	var before []string
	for i := range text {
		now := split(text[:i], false)
		if len(now) < len(before) || !slices.Equal(now[:len(before)], before) {
			t.Fatalf("%q then %q", before, now)
		}
		before = now
	}
	if whole := split(text, true); !slices.Equal(whole[:len(before)], before) {
		t.Errorf("%q then %q", before, whole)
	}
}

func TestSpoken(t *testing.T) {
	for text, want := range map[string]string{
		"Il fera 12 °C à 15h30.":                 "Il fera douze degrés à quinze heures trente.",
		"rendez-vous à 21 h":                     "Rendez-vous à vingt et une heures.",
		"À 9:05, puis à 1h.":                     "À neuf heures cinq, puis à une heure.",
		"La Terre a 4,54 milliards d’années":     "La Terre a quatre virgule cinquante-quatre milliards d'années.",
		"Elle compte 2 102 650 habitants.":       "Elle compte deux millions cent deux mille six cent cinquante habitants.",
		"En 1789, 80 000 personnes":              "En mille sept cent quatre-vingt-neuf, quatre-vingt mille personnes.",
		"Entre -5 et 10-15 minutes":              "Entre moins cinq et dix à quinze minutes.",
		"C’est 50% de 200 €, soit 100€ !":        "C'est cinquante pour cent de deux cents euros, soit cent euros !",
		"Louis XIV, le 1er, du 21e siècle (oui)": "Louis XIV, le premier, du vingt et unième siècle, oui.",
		"• « Bonjour » : dit-il…":                "Bonjour, dit-il.",
		"Pi vaut 3,14159":                        "Pi vaut trois virgule un quatre un cinq neuf.",
		"Il mesure 1,05 m et va à 90 km/h":       "Il mesure un virgule zéro cinq mètres et va à quatre-vingt-dix kilomètres heure.",
		"…":                                      ".",
	} {
		if got := spoken(text); got != want {
			t.Errorf("%q:\n got %q\nwant %q", text, got, want)
		}
	}
}

func TestCardinal(t *testing.T) {
	for n, want := range map[int64]string{
		0: "zéro", 21: "vingt et un", 71: "soixante et onze", 77: "soixante-dix-sept", 80: "quatre-vingts", 81: "quatre-vingt-un",
		91: "quatre-vingt-onze", 99: "quatre-vingt-dix-neuf", 100: "cent", 200: "deux cents", 201: "deux cent un",
		1000: "mille", 1999: "mille neuf cent quatre-vingt-dix-neuf", 200000: "deux cent mille", 1e6: "un million", 80e6: "quatre-vingts millions",
	} {
		if got := cardinal(n); got != want {
			t.Errorf("%d: %q, want %q", n, got, want)
		}
	}
	for n, want := range map[int64]string{2: "deuxième", 5: "cinquième", 9: "neuvième", 21: "vingt et unième", 80: "quatre-vingtième", 1000: "millième"} {
		if got := rank(n); got != want {
			t.Errorf("rank %d: %q, want %q", n, got, want)
		}
	}
}
