package voice

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"tivilauncher/internal/plain"
)

// now is replaced by the tests.
var now = time.Now

var (
	webPlaces = phrases("sur internet", "sur le web", "sur le net", "sur google", "sur la toile", "on the internet", "on the web", "on google")

	volumeVerbs  = set("mets met mettre mettez regle regler monte monter baisse baisser pousse set put turn")
	volumeFiller = set("moi le la the tele tv")

	// Said before "dans 30 minutes".
	sleepOrders = phrases("eteins la tele", "eteins la tv", "eteint la tele", "eteindre la tele", "eteindre la tv",
		"mets la tele en veille", "mets la tv en veille", "mets en veille", "mettre la tele en veille", "veille",
		"minuterie", "mets une minuterie", "mets la minuterie",
		"turn off the tv", "turn the tv off", "turn off the television", "sleep", "sleep timer", "set a sleep timer")

	cancelVerbs = set("annule annules annulez annuler arrete arreter desactive desactiver enleve stoppe cancel stop remove")
	timerNames  = phrases("la minuterie", "la mise en veille", "minuterie", "the timer", "the sleep timer", "sleep timer")

	siteWords  = set("site page")
	siteFiller = set("web internet officiel de du des d l la le les the of moi")

	units = strings.Fields("zero un deux trois quatre cinq six sept huit neuf dix onze douze treize quatorze quinze seize")
	tens  = map[string]int{"vingt": 20, "trente": 30, "quarante": 40, "cinquante": 50, "soixante": 60} //nolint:misspell // French

	weekdays = [][]string{
		set("dimanche sunday"), set("lundi monday"), set("mardi tuesday"), set("mercredi wednesday"),
		set("jeudi thursday"), set("vendredi friday"), set("samedi saturday"),
	}
)

func isWeb(said []word) bool {
	return slices.ContainsFunc(webPlaces, func(p []string) bool { return same2(said, p) })
}

func same2(said []word, phrase []string) bool { return len(said) == len(phrase) && same(said, phrase) }

// volumeLevel finds "mets le son à 30". A level that is not one is no order.
func volumeLevel(said []word) (int, bool) {
	if slices.Contains(volumeVerbs, said[0].plain) {
		said = said[1:]
	}
	said = skip(said, volumeFiller)
	if len(said) < 2 || !slices.Contains(sound, said[0].plain) {
		return 0, false
	}
	said = said[1:]
	exact := slices.Contains([]string{"a", "sur", "to", "at"}, said[0].plain)
	if exact {
		said = said[1:]
	}
	for _, end := range phrases("pour cent", "pourcent", "percent") {
		if n := len(said) - len(end); n > 0 && same(said[n:], end) {
			said = said[:n]
			break
		}
	}
	level, ok := numberOf(said)
	return level, ok && level <= 100
}

// The shortest and longest delays that a sentence can ask for: none sleeps at once.
const soonestSleep, latestSleep = 5, 180

// sleepIn finds "éteins la télé dans 30 minutes".
func sleepIn(said []word) (int, bool) {
	rest, ok := cutStart(said, sleepOrders)
	if !ok || len(rest) < 3 || !slices.Contains([]string{"dans", "in", "de", "for"}, rest[0].plain) {
		return 0, false
	}
	amount, unit := rest[1:len(rest)-1], rest[len(rest)-1].plain
	minutes, ok := numberOf(amount)
	switch unit {
	case "minute", "minutes", "min":
	case "heure", "hour":
		ok = len(amount) == 1 && slices.Contains([]string{"1", "une", "an", "one"}, amount[0].plain)
		minutes = 60
	default:
		ok = false
	}
	return minutes, ok && minutes >= soonestSleep && minutes <= latestSleep
}

// cancelsSleep finds "annule la minuterie".
func cancelsSleep(said []word) bool {
	return slices.Contains(cancelVerbs, said[0].plain) &&
		slices.ContainsFunc(timerNames, func(p []string) bool { return same2(said[1:], p) })
}

// numberOf reads a number from 0 to 100, in digits or in French words.
func numberOf(said []word) (int, bool) {
	if len(said) == 1 {
		if n, err := strconv.Atoi(said[0].plain); err == nil {
			return n, n >= 0
		}
	}
	list := make([]string, 0, len(said))
	for _, w := range said {
		if w.plain != "et" {
			list = append(list, w.plain)
		}
	}
	if len(list) == 0 {
		return 0, false
	}
	if len(list) == 1 && list[0] == "cent" {
		return 100, true
	}
	total := 0
	if len(list) > 1 && list[0] == "quatre" && strings.HasPrefix(list[1], "vingt") {
		total, list = 80, list[2:]
	} else if ten, ok := tens[list[0]]; ok {
		total, list = ten, list[1:]
	}
	if total > 0 && len(list) == 0 {
		return total, true
	}
	if len(list) == 2 && list[0] == "dix" { // dix-sept
		if n := slices.Index(units, list[1]); n >= 7 && n <= 9 {
			return total + 10 + n, true
		}
		return 0, false
	}
	n := slices.Index(units, list[0])
	if len(list) != 1 || n < 0 || total > 0 && n == 0 || total > 0 && total < 60 && n > 9 {
		return 0, false
	}
	return total + n, true
}

// dayOf is how many days from today a sentence about the weather speaks of.
func dayOf(said []word, today time.Time) int {
	for i, w := range said {
		switch w.plain {
		case "demain", "tomorrow":
			if i >= 2 && said[i-1].plain == "apres" {
				return 2
			}
			if i == 1 && said[0].plain == "apres" {
				return 2
			}
			return 1
		case "weekend":
			return daysUntil(time.Saturday, today)
		case "week":
			if i+1 < len(said) && said[i+1].plain == "end" {
				return daysUntil(time.Saturday, today)
			}
		}
		for day, names := range weekdays {
			if slices.Contains(names, w.plain) {
				return daysUntil(time.Weekday(day), today)
			}
		}
	}
	return 0
}

func daysUntil(day time.Weekday, today time.Time) int {
	return (int(day-today.Weekday()) + 7) % 7
}

// siteNames are the sites that can be asked for by their name.
var siteNames = []struct{ name, address string }{
	{"Wikipédia", "https://fr.wikipedia.org/"}, {"Google", "https://www.google.com/"},
	{"Arte", "https://www.arte.tv/fr/"}, {"France TV", "https://www.france.tv/"}, {"TF1", "https://www.tf1.fr/"},
	{"M6", "https://www.m6.fr/"}, {"Le Monde", "https://www.lemonde.fr/"}, {"Le Figaro", "https://www.lefigaro.fr/"},
	{"Libération", "https://www.liberation.fr/"}, {"France Info", "https://www.franceinfo.fr/"},
	{"L'Équipe", "https://www.lequipe.fr/"}, {"Allociné", "https://www.allocine.fr/"},
	{"Marmiton", "https://www.marmiton.org/"}, {"Leboncoin", "https://www.leboncoin.fr/"},
	{"Météo France", "https://meteofrance.com/"}, {"Radio France", "https://www.radiofrance.fr/"},
	{"Netflix", "https://www.netflix.com/"}, {"Prime Video", "https://www.primevideo.com/"},
	{"Disney Plus", "https://www.disneyplus.com/"}, {"Spotify", "https://open.spotify.com/"},
	{"Deezer", "https://www.deezer.com/"}, {"Reddit", "https://www.reddit.com/"}, {"Dailymotion", "https://www.dailymotion.com/"},
}

// endings are those of the addresses that people say.
var endings = set("fr com org net tv eu io be ch ca info gouv")

// siteToOpen finds "va sur arte.tv", "ouvre Wikipédia" and "ouvre le site de…". A
// site that is not known is looked for on the web.
func siteToOpen(text string, said []word, favourites []Favourite) (Intent, bool) {
	rest, ok := cutVerb(said, openVerbs, openPhrases)
	if !ok {
		return Intent{}, false
	}
	rest = skip(rest, siteFiller)
	named := false
	if len(rest) > 1 && slices.Contains(siteWords, rest[0].plain) {
		rest, named = skip(rest[1:], siteFiller), true
	}
	if len(rest) == 0 {
		return Intent{}, false
	}
	if address, ok := favouriteNamed(rest, favourites); ok {
		return Intent{Kind: Site, Text: address}, true
	}
	if host, ok := hostOf(text, rest); ok {
		for _, site := range siteNames { // "art.tv"
			if alikeHosts(host, strings.TrimPrefix(hostname(site.address), "www.")) {
				return Intent{Kind: Site, Text: site.address}, true
			}
		}
		return Intent{Kind: Site, Text: "https://" + host + "/"}, true
	}
	whole := join(rest, " ")
	for _, site := range siteNames {
		name := join(skip(words(site.name), siteFiller), " ")
		if name == whole || len(name) >= 5 && plain.Sounds(name) == plain.Sounds(whole) {
			// "Le monde" is also the world: only as a site.
			if name == "monde" && !named {
				break
			}
			return Intent{Kind: Site, Text: site.address}, true
		}
	}
	if named {
		return Intent{Kind: Browse, Text: text[rest[0].start:rest[len(rest)-1].end]}, true
	}
	return Intent{}, false
}

// alikeHosts tells whether two addresses are said the same way: "art.tv", "arte.tv".
func alikeHosts(a, b string) bool {
	i, j := strings.LastIndexByte(a, '.'), strings.LastIndexByte(b, '.')
	return a[i:] == b[j:] && plain.Sounds(a[:i]) == plain.Sounds(b[:j])
}

func hostname(address string) string {
	_, rest, _ := strings.Cut(address, "://")
	host, _, _ := strings.Cut(rest, "/")
	return host
}

// hostOf reads an address that is all of what was said: "arte.tv", "arte point tv".
func hostOf(text string, said []word) (string, bool) {
	raw := strings.ToLower(text[said[0].start:said[len(said)-1].end])
	raw = strings.NewReplacer(" point ", ".", " dot ", ".", " . ", ".", ". ", ".").Replace(raw)
	i := strings.LastIndexByte(raw, '.')
	if i <= 0 || !slices.Contains(endings, raw[i+1:]) {
		return "", false
	}
	for _, label := range strings.Split(raw, ".") {
		if label == "" || len(label) > 63 || strings.Trim(label, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" ||
			strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return "", false
		}
	}
	return raw, true
}
