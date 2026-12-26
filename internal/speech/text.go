package speech

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// minSentence is in characters: the model says shorter ones badly, so they go
// with the next one.
const minSentence = 15

// split cuts a text into sentences to say one by one. While the text is still
// coming, whole is false and what may go on is left out.
func split(text string, whole bool) []string {
	var sentences []string
	start := 0
	add := func(end int) {
		piece := strings.TrimSpace(text[start:end])
		if utf8.RuneCountInString(piece) < minSentence && (!whole || end < len(text)) {
			return // kept for the next one
		}
		if strings.ContainsFunc(piece, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			sentences = append(sentences, piece)
		}
		start = end
	}
	for i, r := range text {
		next, _ := utf8.DecodeRuneInString(text[i+utf8.RuneLen(r):])
		switch {
		case r == '\n':
			add(i + 1)
		case strings.ContainsRune(".!?…", r) && unicode.IsSpace(next) && !abbreviated(text[start:i]):
			add(i + utf8.RuneLen(r))
		}
	}
	if whole && start < len(text) {
		add(len(text))
	}
	return sentences
}

// abbreviated reports whether a dot after this does not end a sentence, as in
// "M. Dupont" and "J. K. Rowling".
func abbreviated(before string) bool {
	word := before[strings.LastIndexFunc(before, unicode.IsSpace)+1:]
	first, size := utf8.DecodeRuneInString(word)
	return size == len(word) && unicode.IsUpper(first) || word == "Dr" || word == "St"
}

var (
	thousands = regexp.MustCompile(`(\d)[ \x{00a0}\x{202f}.](\d{3})\b`)
	hours     = regexp.MustCompile(`\b(\d{1,2}) ?[h:] ?([0-5]\d)\b`)
	onlyHour  = regexp.MustCompile(`\b(\d{1,2}) ?h\b`)
	oneHour   = regexp.MustCompile(`\b1 heures\b`)
	lateHour  = regexp.MustCompile(`\b21 heures\b`)
	money     = regexp.MustCompile(`([$€£]) ?(\d+(?:[.,]\d+)?)`)
	first     = regexp.MustCompile(`\b1(er|re|ère)\b`)
	ordinal   = regexp.MustCompile(`\b(\d+)(?:e|ème|è)\b`)
	negative  = regexp.MustCompile(`(^|[\s(])[-−](\d)`)
	between   = regexp.MustCompile(`(\d) ?[-–] ?(\d)`)
	number    = regexp.MustCompile(`\d+(?:[.,]\d+)?`)
	spaces    = regexp.MustCompile(`\s+`)
	units     = strings.NewReplacer(
		"km/h", " kilomètres heure", "°C", " degrés", "°F", " degrés Fahrenheit", "°", " degrés", "%", " pour cent",
		"€", " euros", "$", " dollars", "£", " livres", "&", " et ", "=", " égale ", "×", " fois ", "÷", " divisé par ", "+", " plus ",
		"m²", " mètres carrés", "km²", " kilomètres carrés", "m³", " mètres cubes",
	)
	shortUnits = regexp.MustCompile(`(\d) ?(km|cm|mm|kg|min|ml|cl|m|g|l|L)\b`)
	unitNames  = map[string]string{
		"km": "kilomètres", "cm": "centimètres", "mm": "millimètres", "kg": "kilos", "min": "minutes",
		"ml": "millilitres", "cl": "centilitres", "m": "mètres", "g": "grammes", "l": "litres", "L": "litres",
	}
	// What the model was trained without.
	symbols = strings.NewReplacer(
		"’", "'", "‘", "'", "«", "", "»", "", "“", "", "”", "", "„", "", `"`, "", "•", "", "(", ", ", ")", ", ", "[", "", "]", "",
		";", ",", ":", ",", "–", ",", "—", ",", "/", " ", "*", "", "_", " ", "#", "", "…", ".",
	)
	doubled = regexp.MustCompile(`\s*,(?:\s*,)+`)
	hanging = regexp.MustCompile(`\s+([,.])`)
)

// spoken writes a French sentence the way it is said: the model stumbles on
// digits and symbols.
func spoken(s string) string {
	for previous := ""; previous != s; { // "1 000 000" shares its digits
		previous, s = s, thousands.ReplaceAllString(s, "$1$2")
	}
	s = hours.ReplaceAllStringFunc(s, func(m string) string {
		part := hours.FindStringSubmatch(m)
		if part[2] == "00" {
			return part[1] + " heures"
		}
		return part[1] + " heures " + strings.TrimPrefix(part[2], "0")
	})
	s = onlyHour.ReplaceAllString(s, "$1 heures")
	s = oneHour.ReplaceAllString(s, "une heure")
	s = lateHour.ReplaceAllString(s, "vingt et une heures")
	s = money.ReplaceAllString(s, "$2$1")
	s = units.Replace(s)
	s = shortUnits.ReplaceAllStringFunc(s, func(m string) string {
		part := shortUnits.FindStringSubmatch(m)
		return part[1] + " " + unitNames[part[2]]
	})
	s = first.ReplaceAllStringFunc(s, func(m string) string {
		if m == "1er" {
			return "premier"
		}
		return "première"
	})
	s = ordinal.ReplaceAllStringFunc(s, func(m string) string {
		n, err := strconv.ParseInt(ordinal.FindStringSubmatch(m)[1], 10, 64)
		if err != nil {
			return m
		}
		return rank(n)
	})
	s = negative.ReplaceAllString(s, "${1}moins $2")
	s = between.ReplaceAllString(s, "$1 à $2")
	s = number.ReplaceAllStringFunc(s, digits)
	s = symbols.Replace(s)
	s = doubled.ReplaceAllString(s, ",")
	s = strings.TrimLeft(strings.TrimSpace(spaces.ReplaceAllString(hanging.ReplaceAllString(s, "$1"), " ")), ", ")
	if s == "" {
		return ""
	}
	if last, _ := utf8.DecodeLastRuneInString(s); !strings.ContainsRune(".!?", last) {
		s = strings.TrimRight(s, ", ") + "."
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[size:]
}

func digits(s string) string {
	whole, decimals, cut := strings.Cut(strings.Replace(s, ".", ",", 1), ",")
	n, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || n >= 1e12 || (len(whole) > 1 && whole[0] == '0') {
		// Too long, or a code: digit by digit.
		var out []string
		for _, r := range whole {
			out = append(out, small[r-'0'])
		}
		whole = strings.Join(out, " ")
	} else {
		whole = cardinal(n)
	}
	if !cut {
		return whole
	}
	out := []string{whole, "virgule"}
	for len(decimals) > 1 && decimals[0] == '0' {
		out, decimals = append(out, small[0]), decimals[1:]
	}
	if len(decimals) > 3 {
		for _, r := range decimals {
			out = append(out, small[r-'0'])
		}
		return strings.Join(out, " ")
	}
	n, _ = strconv.ParseInt(decimals, 10, 64)
	return strings.Join(append(out, cardinal(n)), " ")
}

var (
	small = []string{
		"zéro", "un", "deux", "trois", "quatre", "cinq", "six", "sept", "huit", "neuf", "dix", "onze", "douze", "treize",
		"quatorze", "quinze", "seize", "dix-sept", "dix-huit", "dix-neuf",
	}
	//nolint:misspell // French
	tens = []string{"", "", "vingt", "trente", "quarante", "cinquante", "soixante", "soixante", "quatre-vingt", "quatre-vingt"}
)

// cardinal writes a number below 10^12.
func cardinal(n int64) string {
	for _, scale := range []struct {
		value int64
		name  string
	}{{1e9, "milliard"}, {1e6, "million"}, {1000, "mille"}} {
		count, rest := n/scale.value, n%scale.value
		if count == 0 {
			continue
		}
		var words string
		switch {
		case scale.value == 1000 && count == 1:
			words = "mille"
		case scale.value == 1000: // "quatre-vingt mille", without an s
			words = hundreds(count)
			if strings.HasSuffix(words, "vingts") || strings.HasSuffix(words, "cents") {
				words = strings.TrimSuffix(words, "s")
			}
			words += " mille"
		default:
			words = hundreds(count) + " " + scale.name
			if count > 1 {
				words += "s"
			}
		}
		if rest > 0 {
			words += " " + cardinal(rest)
		}
		return words
	}
	return hundreds(n)
}

func hundreds(n int64) string {
	count, rest := n/100, n%100
	if count == 0 {
		return below100(rest)
	}
	words := "cent"
	if count > 1 {
		words = small[count] + " cent"
		if rest == 0 {
			words += "s"
		}
	}
	if rest > 0 {
		words += " " + below100(rest)
	}
	return words
}

func below100(n int64) string {
	if n < 20 {
		return small[n]
	}
	ten, unit := n/10, n%10
	if ten == 7 || ten == 9 {
		unit += 10
	}
	switch {
	case n == 80:
		return "quatre-vingts"
	case unit == 0:
		return tens[ten]
	case ten < 8 && unit%10 == 1:
		return tens[ten] + " et " + small[unit]
	}
	return tens[ten] + "-" + small[unit]
}

// rank is "vingt et unième" for 21.
func rank(n int64) string {
	if n >= 1e12 {
		return strconv.FormatInt(n, 10)
	}
	words := cardinal(n)
	switch {
	case strings.HasSuffix(words, "cinq"):
		return words + "uième"
	case strings.HasSuffix(words, "neuf"):
		return strings.TrimSuffix(words, "f") + "vième"
	case strings.HasSuffix(words, "vingts"), strings.HasSuffix(words, "cents"), strings.HasSuffix(words, "ions"), strings.HasSuffix(words, "iards"):
		return strings.TrimSuffix(words, "s") + "ième"
	}
	return strings.TrimSuffix(words, "e") + "ième"
}
