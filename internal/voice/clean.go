package voice

import (
	"regexp"
	"slices"
	"strings"
)

// Whisper describes noises in brackets, between stars or with notes.
var noises = regexp.MustCompile(`\[[^\]]*\]|\([^)]*\)|\*[^*]*\*|[♪♫]`)

// Whisper learnt from subtitles: given a noise, it makes up their credits.
// Compared without accents, capitals or punctuation.
var (
	creditParts = []string{
		"sous titres realises", "sous titres par", "sous titres faits par", "sous titrage st", "sous titrage societe",
		"sous titrage fr", "soustitreur", "amara org", "merci d avoir regarde", "merci de votre attention",
		"abonnez vous a", "n oubliez pas de vous abonner", "a bientot pour une nouvelle video", "a la prochaine video",
		"thanks for watching", "thank you for watching", "subtitles by", "subtitled by", "captions by",
		"subscribe to", "see you in the next video",
	}
	wholeInventions = []string{
		"", "merci", "merci beaucoup", "c est", "bye", "au revoir", "you", "thank you", "thanks",
		"abonnez vous", "sous titrage", "a bientot", "musique", "music", "applaudissements", "applause", "silence",
	}
)

// clean returns the text on one line, or nothing if whisper made it up.
func clean(text string) string {
	text = strings.Join(strings.Fields(noises.ReplaceAllString(text, " ")), " ")
	text = once(text)
	plain := normal(text)
	if slices.Contains(wholeInventions, plain) {
		return ""
	}
	for _, part := range creditParts {
		if strings.Contains(plain, part) {
			return ""
		}
	}
	// The prompt itself comes back at times.
	for _, prompt := range prompts {
		if plain == normal(prompt) {
			return ""
		}
	}
	return text
}

var sentence = regexp.MustCompile(`[^.!?…]+[.!?…]*\s*`)

// once keeps one of the same sentences in a row: the large model often repeats a
// short order.
func once(text string) string {
	parts := sentence.FindAllString(text, -1)
	if len(parts) < 2 {
		return text
	}
	for _, part := range parts[1:] {
		if normal(part) != normal(parts[0]) {
			return text
		}
	}
	return strings.TrimSpace(parts[0])
}
