package plain

import (
	"slices"
	"strings"
	"unicode"
)

// Sounds returns roughly what a French speaker hears in s, for a name written
// by speech recognition to be found again. The words are not kept apart: a name
// heard may be cut anywhere.
func Sounds(s string) string {
	words := Words(s)
	for i, word := range words {
		// A consonant alone is spelled out, mostly the English way in names.
		if len(word) == 1 && strings.Contains("bcdgptv", word) {
			words[i] = word + "i"
		}
	}
	in := slices.DeleteFunc([]rune(strings.Join(words, "")), func(r rune) bool { return unicode.Is(unicode.Mn, r) })
	whole := in // "Ponce": the last letter is silent, but softens the one before
	if len(in) > 1 && in[len(in)-1] == 'e' {
		in = in[:len(in)-1]
	}

	var out []rune
	add := func(r rune) {
		// Doubled letters are heard once, but not doubled digits.
		if len(out) == 0 || out[len(out)-1] != r || unicode.IsDigit(r) {
			out = append(out, r)
		}
	}
	for i := 0; i < len(in); i++ {
		rest := string(in[i:min(i+3, len(in))])
		starts := func(prefix string) bool { return strings.HasPrefix(rest, prefix) }
		soft := i+1 < len(whole) && strings.ContainsRune("eiy", whole[i+1])
		switch {
		case starts("eau"):
			add('o')
			i += 2
		case starts("au"):
			add('o')
			i++
		case starts("ee"), starts("ea"):
			add('i')
			i++
		case starts("oo"), starts("ou"):
			add('u')
			i++
		case starts("ch"), starts("sh"):
			add('S') // a single sound, unlike any letter
			i++
		case starts("ph"):
			add('f')
			i++
		case starts("ck"), starts("qu"):
			add('k')
			i++
		case starts("gue"), starts("gui"), starts("guy"): // the u only keeps the g hard
			add('g')
			i++
		case in[i] == 'c' && soft:
			add('s')
		case in[i] == 'c', in[i] == 'q':
			add('k')
		case in[i] == 'g' && soft:
			add('j')
		case in[i] == 'y':
			add('i')
		case in[i] == 'w':
			add('u')
		case in[i] == 'x':
			add('k')
			add('s')
		case in[i] != 'h':
			add(in[i])
		}
	}
	return string(out)
}
