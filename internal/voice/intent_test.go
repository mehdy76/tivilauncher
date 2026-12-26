package voice

import "testing"

var testApps = []App{
	{"youtube", "YouTube"}, {"jellyfin", "Jellyfin"}, {"twitch", "Twitch"},
	{"steam", "Steam Big Picture"}, {"plex", "Plex"}, {"equipe", "L'Équipe"},
}

func TestParse(t *testing.T) {
	open := func(id string) Intent { return Intent{Kind: Open, App: id} }
	only := func(k Kind) Intent { return Intent{Kind: k} }
	twitch := func(q string) Intent { return Intent{Kind: TwitchSearch, Text: q} }
	for text, want := range map[string]Intent{
		"ouvre Youtube s'il te plaît":           open("youtube"),
		"Ouvrez au tube s'il te plaît.":         open("youtube"),
		"Ouvre-moi You Tube !":                  open("youtube"),
		"Est-ce que tu peux lancer Jellyfin ?":  open("jellyfin"),
		"Lance Géliphain":                       open("jellyfin"),
		"Lance j'ai l'ifin.":                    open("jellyfin"),
		"YouTube.":                              open("youtube"),
		"Mets Twitch":                           open("twitch"),
		"va sur l'application Plex":             open("plex"),
		"ouvre L'Équipe":                        open("equipe"),
		"Lance Steam Big Picture maintenant":    open("steam"),
		"Could you open YouTube, please?":       open("youtube"),
		"Launch the Jellyfin app":               open("jellyfin"),
		"ouvre Steam":                           open("steam"),
		"Go to Twitch":                          open("twitch"),
		"Monte le son.":                         only(VolumeUp),
		"Montre le son.":                        only(VolumeUp),
		"monte un peu le volume stp":            only(VolumeUp),
		"plus fort":                             only(VolumeUp),
		"remets le son":                         only(VolumeUp),
		"Turn up the volume.":                   only(VolumeUp),
		"turn the volume up":                    only(VolumeUp),
		"volume up":                             only(VolumeUp),
		"Baisse un peu le volume.":              only(VolumeDown),
		"moins fort":                            only(VolumeDown),
		"Turn it down":                          only(VolumeDown),
		"turn it up a bit":                      only(VolumeUp),
		"volume down":                           only(VolumeDown),
		"Coupe le son.":                         only(Mute),
		"mets en sourdine":                      only(Mute),
		"Mute.":                                 only(Mute),
		"turn off the sound":                    only(Mute),
		"Retourne à l'accueil.":                 only(Home),
		"Accueil":                               only(Home),
		"go back to the home screen":            only(Home),
		"Retour":                                only(Back),
		"reviens en arrière":                    only(Back),
		"Go back.":                              only(Back),
		"quel temps fait-il":                    only(Weather),
		"Quel temps fait-il aujourd'hui ?":      only(Weather),
		"Est-ce qu'il va pleuvoir demain ?":     only(Weather),
		"Quelle est la météo ?":                 only(Weather),
		"donne-moi la météo de demain":          only(Weather),
		"What's the weather like today?":        only(Weather),
		"cherche Zerator sur Twitch":            twitch("Zerator"),
		"Peux-tu chercher Étoiles sur Twitch ?": twitch("Étoiles"),
		"cherche sur Twitch Kameto Corp":        twitch("Kameto Corp"),
		"trouve la chaîne de Ponce sur Twitch":  twitch("Ponce"),
		"Search for Just Chatting on Twitch":    twitch("Just Chatting"),
		"lance Zerator sur Twitch":              twitch("Zerator"),
	} {
		if got := Parse(text, testApps); got != want {
			t.Errorf("%q: got %+v, want %+v", text, got, want)
		}
	}
}

func TestParseAsks(t *testing.T) {
	for _, text := range []string{
		"qui a inventé YouTube ?",
		"c'est quoi Twitch ?",
		"comment ouvrir YouTube sur un téléphone",
		"qui est Zerator sur Twitch",
		"ouvre Twitter",
		"ouvre la porte",
		"lance une vidéo de chat sur YouTube",
		"ne monte pas le son",
		"baisse la lumière",
		"pourquoi le son est plus fort pendant les publicités",
		"combien de temps fait un marathon",
		"quelle est la température de la mer",
		"quel temps fait-il à Marseille",
		"cherche une recette de crêpes",
		"what does back mean",
		"Combien d'habitants y a-t-il à Marseille ?",
		// Never power, whatever comes with it.
		"éteins la télé", "éteins-toi", "éteins l'ordinateur", "arrête l'ordinateur", "redémarre",
		"redémarre le PC s'il te plaît", "mets en veille", "déconnecte-moi", "ferme la session",
		"turn off the TV", "turn off", "shut down", "restart the computer", "sign out", "log out",
		"monte le son et éteins la télé",
		"", "...",
	} {
		if got := Parse(text, testApps); got != (Intent{Kind: Ask, Text: text}) {
			t.Errorf("%q: got %+v", text, got)
		}
	}
}

func TestParseWithoutApps(t *testing.T) {
	if got := Parse("ouvre YouTube", nil); got.Kind != Ask {
		t.Errorf("got %+v", got)
	}
	// Two names as close as each other: better ask than open the wrong one.
	if got := Parse("ouvre Cinema 3", []App{{"a", "Cinema 1"}, {"b", "Cinema 2"}}); got.Kind != Ask {
		t.Errorf("got %+v", got)
	}
}

func TestClean(t *testing.T) {
	for text, want := range map[string]string{
		" Ouvre YouTube.\r\n":                 "Ouvre YouTube.",
		"[Musique]":                           "",
		"*Bruit de la vache*":                 "",
		"(rires) Monte le son.":               "Monte le son.",
		"...":                                 "",
		" -\r\n":                              "",
		"Merci.":                              "",
		"Merci d'avoir regardé cette vidéo !": "",
		"Sous-titres réalisés par la communauté d'Amara.org": "",
		"Sous-titrage ST' 501":              "",
		"Thanks for watching!":              "",
		"Comment enlever les sous-titres ?": "Comment enlever les sous-titres ?",
		"Ouvre YouTube. Lance Jellyfin. Monte le son. Cherche sur Twitch.": "",
	} {
		if got := clean(text); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}
