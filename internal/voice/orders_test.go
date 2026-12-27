package voice

import (
	"testing"
	"time"
)

func TestParseOrders(t *testing.T) {
	now = func() time.Time { return time.Date(2026, 12, 27, 21, 0, 0, 0, time.UTC) } // a Sunday
	defer func() { now = time.Now }()
	only := func(k Kind) Intent { return Intent{Kind: k} }
	level := func(n int) Intent { return Intent{Kind: VolumeSet, Number: n} }
	day := func(n int) Intent { return Intent{Kind: Weather, Number: n} }
	site := func(address string) Intent { return Intent{Kind: Site, Text: address} }
	browse := func(text string) Intent { return Intent{Kind: Browse, Text: text} }
	for text, want := range map[string]Intent{
		"Mets le son à 30.":                          level(30),
		"mets le volume à trente":                    level(30),
		"Mets le volume à 50 %.":                     level(50),
		"baisse le son à vingt-cinq pour cent":       level(25),
		"volume 70":                                  level(70),
		"son à soixante-dix-sept":                    level(77),
		"mets le son à quatre-vingt-dix-neuf":        level(99),
		"set the volume to 40 percent":               level(40),
		"mets le son à zéro":                         level(0),
		"mets le son à cent":                         level(100),
		"Mets en pause.":                             only(Pause),
		"pause":                                      only(Pause),
		"arrête la vidéo":                            only(Pause),
		"Reprends la lecture.":                       only(Play),
		"reprends":                                   only(Play),
		"Passe à la vidéo suivante.":                 only(Next),
		"chanson suivante":                           only(Next),
		"next song":                                  only(Next),
		"remets la chanson précédente":               only(Previous),
		"Quelles sont les infos ?":                   only(News),
		"montre-moi les actualités du jour":          only(News),
		"show me the news":                           only(News),
		"Ouvre Découvrir.":                           only(Discover),
		"montre l'onglet découvrir":                  only(Discover),
		"Découvrir.":                                 only(Discover),
		"Discover.":                                  only(Discover),
		"Ouvre Discover.":                            only(Discover),
		"open discover":                              only(Discover),
		"Affiche les statistiques du PC.":            only(Stats),
		"Quelle est la météo de samedi ?":            day(6),
		"quel temps fera-t-il après-demain":          day(2),
		"la météo de dimanche":                       day(0),
		"quel temps fera-t-il ce week-end":           day(6),
		"Ouvre les téléchargements.":                 only(Downloads),
		"où en sont mes téléchargements ?":           only(Downloads),
		"affiche les torrents":                       only(Downloads),
		"montre-moi l'état des téléchargements":      only(Downloads),
		"Ouvre qBittorrent.":                         only(Downloads),
		"ouvre Q BitTorrent":                         only(Downloads),
		"qu'est-ce qui se télécharge en ce moment":   only(Downloads),
		"show my downloads":                          only(Downloads),
		"What's downloading?":                        only(Downloads),
		"how are my downloads going":                 only(Downloads),
		"Va sur arte.tv.":                            site("https://www.arte.tv/fr/"),
		"va sur art.tv":                              site("https://www.arte.tv/fr/"),
		"va sur arte point tv":                       site("https://www.arte.tv/fr/"),
		"ouvre example.com":                          site("https://example.com/"),
		"Ouvre Wikipédia.":                           site("https://fr.wikipedia.org/"),
		"Ouvre le site du Monde.":                    site("https://www.lemonde.fr/"),
		"ouvre lemonde.fr":                           site("https://www.lemonde.fr/"),
		"ouvre le site de la mairie de Lyon":         browse("mairie de Lyon"),
		"Cherche sur Internet la recette des œufs":   browse("recette des œufs"),
		"recherche les horaires du train sur Google": browse("horaires du train"),
		"search the web for cats":                    {Kind: Ask, Text: "search the web for cats"},
		"ouvre L'Équipe":                             {Kind: Open, App: "equipe"}, // an application comes first
	} {
		if got := Parse(text, testApps); got != want {
			t.Errorf("%q: got %+v, want %+v", text, got, want)
		}
	}
	for _, text := range []string{
		"mets le son à 300", "mets le son à trente et zéro", "le son à", "mets le son", "son à 30 mètres d'ici",
		"arrête", "arrête la télé", "arrête tout", "mets l'épisode suivant", "reprends ma série", "suivant qui ?",
		"reprends le film Dune", "quelles sont les infos sur la grève", "les nouvelles de Maupassant",
		"ouvre le monde", "ouvre un site", "va sur la lune", "lance le site",
		"quel est le site de la bataille", "cherche sur Internet", "affiche les statistiques de Mbappé",
		"télécharge Dune", "télécharge", "télécharger un film", "arrête les téléchargements", "download this film", "download",
		"mets les téléchargements en pause", "quelle est la vitesse de téléchargement", "c'est quoi un torrent",
		"où en est le téléchargement de Dune", "supprime les torrents",
		"éteins le site", "redémarre le navigateur", "quel temps fait-il samedi à Lyon",
	} {
		if got := Parse(text, testApps); got != (Intent{Kind: Ask, Text: text}) {
			t.Errorf("%q: got %+v", text, got)
		}
	}
}
