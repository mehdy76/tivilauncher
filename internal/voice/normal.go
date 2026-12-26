package voice

import (
	"strings"

	"tivilauncher/internal/plain"
)

// word is a word as it is compared, and where it stands in the text.
type word struct {
	plain      string
	start, end int
}

// words cuts a text at whatever is not a letter or a digit.
func words(text string) []word {
	var out []word
	start := -1
	flush := func(end int) {
		if start >= 0 {
			out = append(out, word{plain.Letters(text[start:end]), start, end})
			start = -1
		}
	}
	for i, r := range text {
		if plain.InWord(r) {
			if start < 0 {
				start = i
			}
		} else {
			flush(i)
		}
	}
	flush(len(text))
	return out
}

// normal is the text without accents, capitals or punctuation.
func normal(text string) string { return join(words(text), " ") }

func join(list []word, separator string) string {
	var b strings.Builder
	for i, w := range list {
		if i > 0 {
			b.WriteString(separator)
		}
		b.WriteString(w.plain)
	}
	return b.String()
}
