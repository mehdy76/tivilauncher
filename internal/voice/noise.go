package voice

import "slices"

var (
	noiseVerbs = set("fais fait faire faites joue jouer imite imites imiter genere generer cree creer invente inventer produis produire " + //nolint:misspell // French
		"make play do create generate imitate")
	noiseMimics   = set("imite imites imiter imitate")
	noiseAgain    = set("refais refaire refait rejoue rejouer repete repeter encore repeat replay again")
	noiseArticles = set("moi nous me us un une le la l les des du a an the petit gros grand some")
	noiseNames    = set("bruit bruits bruitage bruitages cri cris son sons sound sounds noise noises")
	noiseLinks    = set("de d du des of like qui que comme from that")
)

// ParseNoise finds an order to make a noise: "fais un bruit de vache", "imite un chien",
// "make a cow noise". Text is what to make, "" for the last one again. A title such as
// "mets Le Bruit des glaçons" is not one, nor is a question.
func ParseNoise(text string) (Intent, bool) {
	said := trimPolite(words(text))
	if len(said) == 0 {
		return Intent{}, false
	}
	is := func(w word, list []string) bool { return slices.Contains(list, w.plain) }
	from := func(rest []word) (Intent, bool) {
		return Intent{Kind: Noise, Text: text[rest[0].start:rest[len(rest)-1].end]}, true
	}
	if is(said[0], noiseAgain) {
		if rest := skip(said[1:], append(slices.Clone(noiseArticles), "encore", "ce", "that", "meme", "same")); len(rest) == 1 && is(rest[0], noiseNames) {
			return Intent{Kind: Noise}, true
		}
		return Intent{}, false
	}
	if last := said[len(said)-1]; last.plain == "youtube" || last.plain == "twitch" {
		return Intent{}, false
	}
	if is(said[0], noiseVerbs) {
		rest := skip(said[1:], noiseArticles)
		switch {
		case len(rest) == 0:
			return Intent{}, false
		case is(said[0], noiseMimics):
			return from(rest)
		case len(rest) > 2 && is(rest[0], noiseNames) && is(rest[1], noiseLinks):
			return from(rest)
		case len(rest) > 1 && is(rest[len(rest)-1], set("noise noises sound sounds")): // "a cow noise"
			return from(rest)
		}
		return Intent{}, false
	}
	if said[0].plain == "un" || said[0].plain == "a" {
		said = said[1:]
	}
	if len(said) > 2 && is(said[0], set("bruit bruitage noise sound")) && is(said[1], set("de d du des of")) {
		return from(said)
	}
	return Intent{}, false
}
