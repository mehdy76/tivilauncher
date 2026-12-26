// Package plain gives texts the form in which they are compared, whatever their
// accents, capitals and punctuation.
package plain

import (
	"strings"
	"unicode"
)

var accents = strings.NewReplacer(
	"à", "a", "â", "a", "ä", "a", "á", "a", "ã", "a", "å", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"î", "i", "ï", "i", "í", "i", "ì", "i",
	"ô", "o", "ö", "o", "ó", "o", "ò", "o", "õ", "o",
	"û", "u", "ü", "u", "ù", "u", "ú", "u",
	"ç", "c", "ñ", "n", "ÿ", "y", "œ", "oe", "æ", "ae",
)

// Letters returns s without capitals or accents.
func Letters(s string) string { return accents.Replace(strings.ToLower(s)) }

// Words returns the words of s, each through Letters. Whatever is not part of a
// word separates two of them.
func Words(s string) []string {
	list := strings.FieldsFunc(s, func(r rune) bool { return !InWord(r) })
	for i, word := range list {
		list[i] = Letters(word)
	}
	return list
}

// InWord reports whether r is part of a word: a letter, a digit, or an accent
// written apart from its letter.
func InWord(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r)
}
