package voice

import (
	"strings"
	"unicode"
)

var plainLetters = strings.NewReplacer(
	"à", "a", "â", "a", "ä", "a", "á", "a", "ã", "a", "å", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"î", "i", "ï", "i", "í", "i", "ì", "i",
	"ô", "o", "ö", "o", "ó", "o", "ò", "o", "õ", "o",
	"û", "u", "ü", "u", "ù", "u", "ú", "u",
	"ç", "c", "ñ", "n", "ÿ", "y", "œ", "oe", "æ", "ae",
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
			out = append(out, word{plainLetters.Replace(strings.ToLower(text[start:end])), start, end})
			start = -1
		}
	}
	for i, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r) {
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
