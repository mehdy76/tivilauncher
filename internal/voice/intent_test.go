package voice

import "testing"

// Weather is the kind of the orders of a module.
const (
	Weather   Kind = "weather"
	Downloads Kind = "qbittorrent"
	Seerr     Kind = "seerr"
	Files     Kind = "files"
	Videos    Kind = "videos"
	Games     Kind = "games"
)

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
		"Est-ce qu'il va pleuvoir demain ?":     {Kind: Weather, Number: 1},
		"Quelle est la météo ?":                 only(Weather),
		"donne-moi la météo de demain":          {Kind: Weather, Number: 1},
		"What's the weather like today?":        only(Weather),
		"Ouvre Seerr.":                          only(Seerr),
		"montre-moi mes demandes de films":      only(Seerr), //nolint:misspell // French
		"ouvre l'explorateur de fichiers":       only(Files),
		"montre-moi les fichiers":               only(Files),
		"Open the file explorer.":               only(Files),
		"lance les mini jeux":                   only(Games),
		"On joue à Snake ?":                     {Kind: Games, Number: 1},
		"Lance une partie de casse-briques":     {Kind: Games, Number: 3},
		"Let's play 2048":                       {Kind: Games, Number: 5},
		"quel est le meilleur jeu de société ?": {Kind: Ask, Text: "quel est le meilleur jeu de société ?"},
		"ouvre les vidéos":                      only(Videos),
		"montre-moi mes vidéos":                 only(Videos),
		"Show me my videos.":                    only(Videos),
		"montre les vidéos de YouTube":          {Kind: Ask, Text: "montre les vidéos de YouTube"},
		"cherche Ponce vidéos sur Twitch":       twitch("Ponce vidéos"),
		"mets la vidéo en pause":                only(Pause),
		"vidéo suivante":                        only(Next),
		"ferme la vidéo":                        {Kind: Ask, Text: "ferme la vidéo"},
		"quel fichier prend de la place ?":      {Kind: Ask, Text: "quel fichier prend de la place ?"},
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

func TestParseMultitasking(t *testing.T) {
	corner := func(id string) Intent { return Intent{Kind: Corner, App: id} }
	closing := func(id string) Intent { return Intent{Kind: Close, App: id} }
	for text, want := range map[string]Intent{
		"Mets YouTube dans un coin.":                corner("youtube"),
		"mets Twitch en petit":                      corner("twitch"),
		"place Jellyfin dans le coin":               corner("jellyfin"),
		"Peux-tu mettre Plex dans un coin ?":        corner("plex"),
		"mets-moi l'application Plex en petit":      corner("plex"),
		"mets L'Équipe dans un coin":                corner("equipe"),
		"put YouTube in a corner":                   corner("youtube"),
		"Could you put Twitch in the corner please": corner("twitch"),
		"Ferme YouTube.":                            closing("youtube"),
		"quitte Twitch":                             closing("twitch"),
		"close Jellyfin":                            closing("jellyfin"),
		"tu peux fermer l'application Plex ?":       closing("plex"),
		"ferme Steam":                               closing("steam"),
		"quit the YouTube app":                      closing("youtube"),
	} {
		if got := Parse(text, testApps); got != want {
			t.Errorf("%q: got %+v, want %+v", text, got, want)
		}
	}
	for _, text := range []string{
		"ferme", "close", "ferme les volets", "ferme la porte", "ferme-la", "ferme les yeux", "ferme Twitter",
		"close the door", "quitte la pièce", "comment fermer YouTube ?", "il ferme YouTube", "close to you",
		"ferme YouTube et éteins la télé", "YouTube ferme ses portes",
		"mets dans un coin", "mets la table dans un coin", "mets le son en petit", "dans un coin",
		"YouTube dans un coin", "mets YouTube dans un coin de ta tête", "put it in a corner",
		"qui a mis YouTube dans un coin ?",
	} {
		if got := Parse(text, testApps); got != (Intent{Kind: Ask, Text: text}) {
			t.Errorf("%q: got %+v", text, got)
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

func TestParseSleepTimer(t *testing.T) {
	for text, want := range map[string]Intent{
		"Éteins la télé dans 30 minutes.":           {Kind: SleepTimer, Number: 30},
		"Tu peux éteindre la télé dans une heure ?": {Kind: SleepTimer, Number: 60},
		"Mets en veille dans vingt-cinq minutes":    {Kind: SleepTimer, Number: 25},
		"Mets une minuterie de 90 minutes":          {Kind: SleepTimer, Number: 90},
		"Turn off the TV in 15 minutes":             {Kind: SleepTimer, Number: 15},
		"Annule la minuterie":                       {Kind: SleepCancel},
		"Cancel the sleep timer":                    {Kind: SleepCancel},
	} {
		if got := Parse(text, nil); got != want {
			t.Errorf("Parse(%q) = %+v, want %+v", text, got, want)
		}
	}
	// Nothing turns off at once, nor without the whole sentence.
	for _, text := range []string{
		"Éteins la télé", "Éteins la télé maintenant", "Éteins la télé dans 1 minute", "Éteins la télé dans 500 minutes",
		"Éteins le PC dans 30 minutes", "Redémarre dans 30 minutes", "Il a dit d’éteindre la télé dans 30 minutes",
		"Annule", "Éteins la télé dans 3 heures",
	} {
		if got := Parse(text, nil); got.Kind != Ask {
			t.Errorf("Parse(%q) = %+v", text, got)
		}
	}
}
