package voice

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"tivilauncher/internal/plain"
)

// Names are what the user is likely to say, and that no speech recognition knows.
// In each list, the most likely come first.
type Names struct {
	Apps     []string
	Channels []string // of Twitch and YouTube
	Titles   []string // of films and series
}

const (
	// Whisper only reads the end of a prompt that has more than 224 tokens, and
	// each one costs time: about 130 tokens of names.
	maxHint     = 420
	maxHintName = 40
	maxNames    = 600 // compared with what was heard
	maxRun      = 7   // words of a name
)

// Hint is the prompt of whisper: orders as they are written, then names. It tends
// to write a word that it has already read.
func (n Names) Hint(language string) string {
	language = languageOf(language)
	var b strings.Builder
	size := 0
	seen := map[string]bool{}
	add := func(name string) {
		name = strings.Join(strings.Fields(name), " ")
		length := utf8.RuneCountInString(name)
		if name == "" || seen[name] || length > maxHintName || size+length > maxHint {
			return
		}
		seen[name] = true
		if size > 0 {
			b.WriteString(", ")
		}
		b.WriteString(name)
		size += length + 2
	}
	for _, name := range n.Apps {
		add(name)
	}
	for i := range max(len(n.Channels), len(n.Titles)) {
		if i < len(n.Channels) {
			add(n.Channels[i])
		}
		if i < len(n.Titles) {
			add(n.Titles[i])
		}
	}
	if b.Len() == 0 {
		return prompts[language]
	}
	// The orders come last, where whisper goes on from.
	return b.String() + ". " + prompts[language]
}

// withoutHint drops the names that whisper repeats from its prompt when it hears
// nothing clear. An order is never made of three names in a row.
func withoutHint(text, hint string) string {
	names, _, _ := strings.Cut(hint, ". ")
	if strings.Count(text, ",") >= 2 && strings.Contains(normal(names), normal(text)) {
		return ""
	}
	return text
}

// In a sentence with one of these, a name follows.
var (
	// "Mets" is heard in many ways.
	putStart = regexp.MustCompile(`(?i)^(?:mette|mettes|met|m'est)\s`)
	butStart = regexp.MustCompile(`(?i)^(?:mais|mes)\s+(?:moi|le|la|les|l'|un|une|en)\b`)
	notOrder = set("est sont pas ne")

	nameBefore = set("lance lances lancer lancez mets met mettre mettez remets remettre regarder regarde ecouter ecoute voir revoir " +
		"joue jouer cherche chercher trouve trouver ouvre ouvrir reprends reprendre continue continuer passe " +
		"play watch start put find search open resume " +
		"video videos chaine stream live direct episode saison film serie suite clip chanson concert " +
		"channel movie show series season song")
	// Between those and the name.
	nameFiller = set("moi nous le la les l un une des de du d a sur en the a an of for me with avec " +
		"film serie video videos chaine stream live episode saison dernier derniere premier premiere nouveau nouvelle suite " +
		"last latest first new")
	// Said after it.
	nameAfter = set("sur s stp please on dans en est a pour maintenant et ce")
	titles    = strings.NewReplacer("Mr.", "Mister", "Mr ", "Mister ", "MR ", "Mister ")
)

// Correct gives back their spelling to the names that whisper wrote as it heard
// them. A sentence in which no name is expected stays as it is.
func (n Names) Correct(text string) string {
	text = correctPut(text)
	said := words(text)
	list := n.all()
	from, ok := nameStart(said)
	if !ok {
		// A name alone, as it is dictated.
		if name, ok := alike(text, said, list); ok {
			return name
		}
		return text
	}
	best, start, end := "", 0, 0
	bestScore, tie := 0, false
	for i := from; i < len(said); i++ {
		if i > from && !slices.Contains(nameFiller, said[i-1].plain) && !slices.Contains(nameBefore, said[i-1].plain) {
			continue // the middle of something else
		}
		for j := i + 1; j <= min(len(said), i+maxRun); j++ {
			if j < len(said) && !slices.Contains(nameAfter, said[j].plain) {
				continue
			}
			heard := text[said[i].start:said[j-1].end]
			if slices.ContainsFunc(n.Apps, func(app string) bool { return normal(app) == join(said[i:j], " ") }) {
				continue // "sur Twitch" is not the name
			}
			for _, name := range list {
				score := likeness(heard, name.sound, i > 0)
				if score == 0 || score < bestScore {
					continue
				}
				if score == bestScore {
					tie = tie || name.text != best
					continue
				}
				best, start, end, bestScore, tie = name.text, said[i].start, said[j-1].end, score, false
			}
		}
	}
	if best == "" || tie || normal(text[start:end]) == normal(best) {
		return text
	}
	return text[:start] + best + text[end:]
}

// correctPut writes "Mets" at the start of an order: "Mais le son à 30".
func correctPut(text string) string {
	if putStart.MatchString(text) ||
		butStart.MatchString(text) && !slices.ContainsFunc(words(text), func(w word) bool { return slices.Contains(notOrder, w.plain) }) &&
			!strings.HasSuffix(strings.TrimSpace(text), "?") {
		return "Mets" + text[strings.IndexByte(text, ' '):]
	}
	return text
}

// nameStart is where a name may begin.
func nameStart(said []word) (int, bool) {
	said = said[:min(len(said), 40)]
	last := -1
	for i, w := range said {
		if slices.Contains(nameBefore, w.plain) {
			if last < 0 {
				last = i
			}
		} else if last < 0 && slices.Contains(questionWords, w.plain) {
			return 0, false
		}
	}
	return last + 1, last >= 0 && last+1 < len(said)
}

// "Qui a réalisé le film…" is about anything.
var questionWords = set("qui quel quelle quels quelles comment pourquoi quand combien ou who what how why when where which")

type known struct{ text, sound string }

func (n Names) all() []known {
	lists := slices.Concat(n.Apps, n.Channels, n.Titles)
	out := make([]known, 0, len(lists))
	for _, name := range lists[:min(len(lists), maxNames)] {
		name = strings.Join(strings.Fields(name), " ")
		// "Dune : Deuxième partie" is also asked as "Dune", which is another name.
		if sound := ear(name); utf8.RuneCountInString(sound) >= 3 {
			out = append(out, known{name, sound})
		}
	}
	return out
}

func alike(text string, said []word, list []known) (string, bool) {
	if len(said) == 0 || len(said) > maxRun {
		return "", false
	}
	heard := ear(text)
	found := ""
	for _, name := range list {
		if name.sound != heard || name.text == found {
			continue
		}
		if found != "" || normal(name.text) == normal(text) {
			return "", false
		}
		found = name.text
	}
	return found, found != ""
}

// ear is what is compared: letters that sound the same are the same.
func ear(name string) string { return plain.Sounds(titles.Replace(name)) }

// likeness goes from 0, something else, to 1000, the same sound. What differs a
// little must look like a name, with a capital that does not start the sentence.
func likeness(heard, name string, inside bool) int {
	a, b := []rune(ear(heard)), []rune(name)
	if len(a) == 0 || digits(string(a)) != digits(name) { // "Avatar 2" is not "Avatar"
		return 0
	}
	if string(a) == name {
		return 1000 + len(b)
	}
	allowed := 0
	switch {
	case len(b) >= 12:
		allowed = 6
	case len(b) >= 8:
		allowed = 4
	case len(b) >= 5 && inside && capital(heard):
		allowed = 2
	}
	if len(b) >= 8 && !capital(heard) {
		allowed -= 2
	}
	d := soundDistance(a, b)
	if singular := []rune(ear(plural.ReplaceAllString(heard, "$1"))); len(b) >= 8 {
		d = min(d, soundDistance(singular, b))
	}
	if d <= allowed {
		return 1000 - 1000*d/(2*len(b))
	}
	return 0
}

// plural is not heard: "Sciences étonnantes".
var plural = regexp.MustCompile(`(\pL{3})s\b`)

func digits(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, s)
}

func capital(s string) bool {
	return strings.IndexFunc(s, unicode.IsUpper) >= 0
}

// soundDistance counts 1 for another vowel and 2 for any other difference.
func soundDistance(a, b []rune) int {
	vowel := func(r rune) bool { return strings.ContainsRune("aeiou", r) }
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = 2 * j
	}
	for i, x := range a {
		diagonal := row[0]
		row[0] = 2 * (i + 1)
		for j, y := range b {
			cost := diagonal
			switch {
			case x == y:
			case vowel(x) && vowel(y):
				cost++
			default:
				cost += 2
			}
			diagonal = row[j+1]
			row[j+1] = min(cost, row[j]+2, row[j+1]+2)
		}
	}
	return row[len(b)]
}
