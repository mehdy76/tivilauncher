package voice

import (
	"slices"
	"strings"
)

// Kind is what a sentence asks for.
type Kind string

// There is deliberately none to turn off, restart or sign out: a sentence heard
// from the film must not do that. Those are Ask, which only shows an answer.
// Close only ends an application that is named, and it is announced first: it
// can be cancelled for 3 s.
const (
	Open         Kind = "open"
	VolumeUp     Kind = "volume_up" // also turns the sound back on
	VolumeDown   Kind = "volume_down"
	Mute         Kind = "mute"
	Home         Kind = "home"
	Back         Kind = "back"
	Weather      Kind = "weather"
	TwitchSearch Kind = "twitch_search"
	Ask          Kind = "ask"
	Corner       Kind = "corner" // shrink an application into a corner
	Close        Kind = "close"
)

// App is an application that can be named.
type App struct {
	ID   string
	Name string
}

// Intent is what to do.
type Intent struct {
	Kind Kind   `json:"kind"`
	App  string `json:"app"`  // the ID of the application named
	Text string `json:"text"` // what to search, or the whole question
}

func set(list string) []string { return strings.Fields(list) }

// rule recognises a sentence when it has a word of each group, and no word that
// is neither in a group nor a filler. So one unexpected word is enough for the
// sentence to go to the assistant: "qui a inventé le volume" does nothing.
type rule struct {
	kind    Kind
	groups  [][]string
	fillers []string
}

var (
	sound       = set("son volume sound")
	soundFiller = set("le la du de un peu petit coup plus encore moins tele tv the a bit little of on it up down")

	placeFiller = set("a au aux l la le les d de du en vers sur page ecran menu principal go to the screen return retourne " +
		"retourner reviens revenir revient va aller vas back moi menu d")

	weatherFiller = set("quel quelle quels quelles est sont ce que qu il elle t y a la le les l de du des d au aujourd hui demain " +
		"apres midi matin soir nuit week end weekend semaine dehors exterieur actuellement en moment cette pour va vat donne dis moi montre affiche regarde " +
		"voir ouvre previsions prevision fait fera faire like c s is the what whats how it going to will be today tomorrow tonight " +
		"this week outside show me give now for")

	// In order: "go back home" is Home, "baisse un peu plus" is VolumeDown.
	rules = []rule{
		// "Montre", "monde" and "baie" are what whisper makes of them.
		{VolumeUp, [][]string{set("monte monter montez montes montre monde augmente augmenter augmentez hausse raise increase remets remettre retablis reactive unmute"), sound}, soundFiller},
		{VolumeUp, [][]string{set("turn volume"), set("up"), sound}, soundFiller},
		{VolumeUp, [][]string{set("fort louder")}, set("plus un peu encore mets parle a bit little make it")},
		{VolumeUp, [][]string{set("unmute")}, nil},
		{VolumeUp, [][]string{set("turn"), set("it"), set("up")}, set("a bit little")},
		{VolumeDown, [][]string{set("baisse baisser baissez baisses baie diminue diminuer diminuez reduis reduire lower decrease"), sound}, soundFiller},
		{VolumeDown, [][]string{set("turn volume"), set("down"), sound}, soundFiller},
		{VolumeDown, [][]string{set("quieter")}, set("a bit little make it")},
		{VolumeDown, [][]string{set("moins"), set("fort")}, set("un peu mets parle")},
		{VolumeDown, [][]string{set("turn"), set("it"), set("down")}, set("a bit little")},
		{Mute, [][]string{set("coupe couper coupez coupes mute"), sound}, set("le la du de tele tv the")},
		{Mute, [][]string{set("turn"), set("off"), sound}, set("the")},
		{Mute, [][]string{set("mute sourdine muet")}, set("mets met en la le tele tv the it")},

		{Home, [][]string{set("accueil home")}, placeFiller},
		{Back, [][]string{set("retour retourne retourner reviens revenir arriere back precedent precedente")}, placeFiller},

		{Weather, [][]string{set("meteo weather forecast pleuvoir pleut pluie temperature temperatures rain")}, weatherFiller},
		{Weather, [][]string{set("temps"), set("fait fera faire")}, weatherFiller},
	}

	// Said around an order, and left out of it.
	politeStart = phrases("s il te plait", "s il vous plait", "stp", "please", "est ce que", "tu peux", "peux tu", "vous pouvez",
		"pouvez vous", "tu pourrais", "pourrais tu", "pourriez vous", "can you", "could you", "will you", "would you",
		"je veux", "je voudrais", "j aimerais", "i want to", "i would like to", "i d like to", "let s", "ok", "okay", "hey",
		"salut", "bonjour", "dis", "alors", "euh", "bon", "allez", "et", "maintenant", "now", "m", "me", "moi")
	politeEnd = phrases("s il te plait", "s il vous plait", "stp", "svp", "please", "merci", "thanks", "thank you", "maintenant", "now",
		"pour moi", "for me", "sur la tele", "a la tele", "on the tv", "tout de suite", "right now")

	openVerbs = set("ouvre ouvres ouvrez ouvrir lance lances lancez lancer demarre demarrer demarrez mets met mettre mettez affiche afficher " +
		"open launch start run")
	openPhrases = phrases("va sur", "aller sur", "vas sur", "go to", "retourne sur", "reviens sur")
	openFiller  = set("moi nous l la le les the application appli app programme sur")

	searchVerbs = set("cherche cherches cherchez chercher recherche recherches rechercher recherchez trouve trouver trouvez " +
		"search find regarder regarde watch")
	searchPhrases = phrases("look for", "look up")
	searchFiller  = set("moi for la le chaine chaines du de streamer streameur stream live channel the me")

	cornerVerbs   = set("mets met mettre mettez place placer placez put move")
	cornerEndings = phrases("dans un coin", "dans le coin", "en petit", "in a corner", "in the corner", "into a corner",
		"into the corner")
	closeVerbs = set("ferme fermes fermez fermer quitte quittes quittez quitter close quit exit")
)

func phrases(list ...string) [][]string {
	out := make([][]string, len(list))
	for i, p := range list {
		out[i] = strings.Fields(p)
	}
	// The longest first: "est ce que" before "et".
	slices.SortStableFunc(out, func(a, b []string) int { return len(b) - len(a) })
	return out
}

// Parse tells what a sentence in French or English asks for. Whatever is not
// clearly an order is a question for the assistant.
func Parse(text string, apps []App) Intent {
	text = strings.TrimSpace(text)
	ask := Intent{Kind: Ask, Text: text}
	said := trimPolite(words(text))
	if len(said) == 0 {
		return ask
	}
	if query, ok := twitchQuery(text, said); ok {
		return Intent{Kind: TwitchSearch, Text: query}
	}
	// Before opening: "mets YouTube dans un coin" does not open it.
	if id, ok := appToCorner(said, apps); ok {
		return Intent{Kind: Corner, App: id}
	}
	if slices.Contains(closeVerbs, said[0].plain) {
		if id, ok := named(said[1:], apps); ok {
			return Intent{Kind: Close, App: id}
		}
	}
	if id, ok := appToOpen(said, apps); ok {
		return Intent{Kind: Open, App: id}
	}
	for _, r := range rules {
		if r.match(said) {
			return Intent{Kind: r.kind}
		}
	}
	return ask
}

func (r rule) match(said []word) bool {
	found := make([]bool, len(r.groups))
	for _, w := range said {
		known := slices.Contains(r.fillers, w.plain)
		for i, group := range r.groups {
			if slices.Contains(group, w.plain) {
				known, found[i] = true, true
			}
		}
		if !known {
			return false
		}
	}
	return !slices.Contains(found, false)
}

func trimPolite(said []word) []word {
	for changed := true; changed; {
		changed = false
		if rest, ok := cutStart(said, politeStart); ok {
			said, changed = rest, true
		}
		for _, p := range politeEnd {
			if n := len(said) - len(p); n >= 0 && same(said[n:], p) {
				said, changed = said[:n], true
				break
			}
		}
	}
	return said
}

func cutStart(said []word, list [][]string) ([]word, bool) {
	for _, p := range list {
		if len(said) >= len(p) && same(said[:len(p)], p) {
			return said[len(p):], true
		}
	}
	return said, false
}

func same(said []word, phrase []string) bool {
	return slices.EqualFunc(said, phrase, func(w word, p string) bool { return w.plain == p })
}

func cutVerb(said []word, verbs []string, list [][]string) ([]word, bool) {
	if rest, ok := cutStart(said, list); ok {
		return rest, true
	}
	if slices.Contains(verbs, said[0].plain) {
		return said[1:], true
	}
	return said, false
}

func skip(said []word, fillers []string) []word {
	for len(said) > 0 && slices.Contains(fillers, said[0].plain) {
		said = said[1:]
	}
	return said
}

// twitchQuery finds "cherche … sur Twitch", in either order. The query keeps
// its capitals and accents.
func twitchQuery(text string, said []word) (string, bool) {
	rest, ok := cutVerb(said, searchVerbs, searchPhrases)
	if !ok {
		if rest, ok = cutVerb(said, openVerbs, openPhrases); !ok {
			return "", false
		}
	}
	rest = skip(rest, searchFiller)
	n := len(rest)
	switch {
	case n >= 3 && slices.Contains([]string{"sur", "on"}, rest[n-2].plain) && isTwitch(rest[n-1].plain):
		rest = rest[:n-2]
	case n >= 3 && slices.Contains([]string{"sur", "on"}, rest[0].plain) && isTwitch(rest[1].plain):
		rest = skip(rest[2:], searchFiller)
	default:
		return "", false
	}
	if len(rest) == 0 {
		return "", false
	}
	return text[rest[0].start:rest[len(rest)-1].end], true
}

func isTwitch(w string) bool {
	return slices.Contains([]string{"twitch", "twitche", "twitsch", "twich", "tweetch", "tuitch"}, w)
}

// appToOpen finds an application named alone or after a verb.
func appToOpen(said []word, apps []App) (string, bool) {
	rest, ordered := cutVerb(said, openVerbs, openPhrases)
	if ordered {
		return named(rest, apps)
	}
	return closest(rest, apps, false)
}

// appToCorner finds "mets … dans un coin".
func appToCorner(said []word, apps []App) (string, bool) {
	if !slices.Contains(cornerVerbs, said[0].plain) {
		return "", false
	}
	for _, p := range cornerEndings {
		if n := len(said) - len(p); n > 1 && same(said[n:], p) {
			return named(said[1:n], apps)
		}
	}
	return "", false
}

// named finds the application that an order names.
func named(said []word, apps []App) (string, bool) {
	if id, ok := closest(said, apps, true); ok { // for a name with an article
		return id, true
	}
	said = skip(said, openFiller)
	if n := len(said); n > 1 && slices.Contains([]string{"app", "application"}, said[n-1].plain) {
		said = said[:n-1]
	}
	return closest(said, apps, true)
}

// closest is the application whose name, or its first words, sounds like all of
// said. Without an order, only the exact whole name will do.
func closest(said []word, apps []App, ordered bool) (string, bool) {
	heard := []rune(sounds(join(said, "")))
	if len(heard) == 0 {
		return "", false
	}
	best, id, tie := 99, "", false
	for _, app := range apps {
		name := words(app.Name)
		for n := len(name); n > 0; n-- {
			part := []rune(sounds(join(name[:n], "")))
			whole := n == len(name)
			d := distance(heard, part)
			if d > tolerance(len(part), ordered) || !whole && (!ordered || len(part) < 4) {
				continue
			}
			rank := 2 * d
			if !whole {
				rank++ // "Steam" goes before "Steam Link"
			}
			if rank < best {
				best, id, tie = rank, app.ID, false
			} else if rank == best && id != app.ID {
				tie = true
			}
		}
	}
	return id, id != "" && !tie
}

// tolerance is how many letters may differ in a name of that length.
func tolerance(length int, ordered bool) int {
	switch {
	case !ordered || length < 4:
		return 0
	case length < 7: // "Twitter" is not Twitch
		return 1
	}
	return 2
}

// sounds writes alike what whisper confuses: "Jelifin" and "Géliphain".
func sounds(s string) string {
	s = strings.NewReplacer("ph", "f", "y", "i", "ge", "je", "gi", "ji").Replace(s)
	var out []rune
	for _, r := range s {
		if len(out) == 0 || out[len(out)-1] != r {
			out = append(out, r)
		}
	}
	return string(out)
}

// distance is the number of letters to add, remove or change.
func distance(a, b []rune) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i, x := range a {
		diagonal := row[0]
		row[0] = i + 1
		for j, y := range b {
			cost := diagonal
			if x != y {
				cost++
			}
			diagonal = row[j+1]
			row[j+1] = min(cost, row[j]+1, row[j+1]+1)
		}
	}
	return row[len(b)]
}
