package voice

import (
	"strings"
	"testing"
	"unicode/utf8"
)

var testNames = Names{
	Apps: []string{"YouTube", "Jellyfin", "Twitch"},
	Channels: []string{"ZeratoR", "Kameto", "Ponce", "Micode", "Mister V", "Squeezie", "Joueur du Grenier", "Etoiles",
		"Science étonnante", "Maghla", "Solary", "Norman", "Natoo"},
	Titles: []string{"Breaking Bad", "Kaamelott", "Severance", "Dune", "Dune : Deuxième partie", "Lupin", "Dark", "Joker",
		"Parasite", "The Office", "Le Voyage de Chihiro", "Matrix", "La Haine", "Avatar"},
}

func TestCorrect(t *testing.T) {
	for text, want := range map[string]string{
		"Mais la dernière vidéo de My Code.":         "Mets la dernière vidéo de Micode.",
		"Mette Breking bad.":                         "Mets Breaking Bad.",
		"Lance un épisode de Camelot.":               "Lance un épisode de Kaamelott.",
		"Je vais regarder une vidéo de Mr. V.":       "Je vais regarder une vidéo de Mister V.",
		"Mets la dernière vidéo de Skizi, stp":       "Mets la dernière vidéo de Squeezie, stp",
		"Cherche Camito sur Twitch.":                 "Cherche Kameto sur Twitch.",
		"Lance le stream de Pons en direct":          "Lance le stream de Ponce en direct",
		"Mets le stream du joueur du grenié.":        "Mets le stream du Joueur du Grenier.",
		"Lance la chaîne Sciences étonnantes.":       "Lance la chaîne Science étonnante.",
		"Est-ce que tu peux lancer brékingue bade ?": "Est-ce que tu peux lancer brékingue bade ?", // too far
		"My Code":                  "Micode",
		"Mais le son à trente.":    "Mets le son à trente.",
		"Lance le voyage de chiro": "Lance Le Voyage de Chihiro",
	} {
		if got := testNames.Correct(text); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

// What has nothing to do with the names must not become one of them.
func TestCorrectLeavesTheRest(t *testing.T) {
	for _, text := range []string{
		"", "...", "Monte le son.", "Ouvre YouTube.",
		"Lance une vidéo de lapin.", "Mets une vidéo de lapins", "Mets une matrice.", "Lance une vidéo de Lapinou",
		"Qui a peint la Joconde ?", "Quel est le film avec le pont ?", "Qui joue dans Camelot ?",
		"Combien pèse un avocat ?", "Mets une vidéo de cuisine", "Mets de la musique douce",
		"Cherche une recette de crêpes", "Lance le film Titanic", "Mets le film Les Visiteurs",
		"Cherche Gotaga sur Twitch.", "Lance une chanson de Dalida", "Mets une vidéo sur les étoiles de mer",
		"Mets la haie", "Je veux voir un parc", "Lance un film d'horreur", "Mets une chanson de Renaud",
		"Mais le film est nul.", "Mais qui est-ce ?", "Mes amis arrivent", "Lance Normandie Actu",
		"Mets un documentaire sur la Normandie", "Lance Dune", "Mets Dune : Deuxième partie", "Regarde dehors",
		"Mets Avatar 2",
	} {
		if got := testNames.Correct(text); got != text {
			t.Errorf("%q became %q", text, got)
		}
	}
}

func TestHint(t *testing.T) {
	hint := testNames.Hint("fr")
	for _, name := range []string{"Jellyfin", "ZeratoR", "Breaking Bad", "Science étonnante"} {
		if !strings.Contains(hint, name) {
			t.Errorf("%q is not in %q", name, hint)
		}
	}
	if !strings.HasSuffix(hint, prompts["fr"]) || (Names{}).Hint("de") != prompts["fr"] {
		t.Errorf("%q", hint)
	}
	many := Names{Channels: strings.Split(strings.Repeat("Une chaîne parmi d'autres;", 9)+strings.Repeat("x", 90), ";")}
	for i := range 500 {
		many.Titles = append(many.Titles, "Film "+strings.Repeat("é", i%30))
	}
	if n := utf8.RuneCountInString(many.Hint("en")); n > maxHint+80 {
		t.Errorf("%d characters", n)
	}
}
