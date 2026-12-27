package video

import (
	"cmp"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The names of the downloads are made readable by the same rules in
// frontend/src/modules/qbittorrent/titles.ts.
var (
	// label is the site or the group that comes first: "[Group] ", "www.site.com - ".
	label = regexp.MustCompile(`(?i)^\s*(\[[^\]]*\][\s._-]*|www\.[\w-]+\.\w+\s+-\s+)`)
	// initials keep their dots: S.W.A.T., S.H.I.E.L.D.
	initials  = regexp.MustCompile(`(^|[^A-Za-z])((?:[A-Z]\.){2,})`)
	spacedOut = regexp.MustCompile(`\w \w`)
	joining   = regexp.MustCompile(`([\pL\d])\.(\pL)`)

	episode    = regexp.MustCompile(`(?i)^s(\d{1,2})e(\d{1,4})(?:-?e?(\d{1,4}))?$`)
	crossed    = regexp.MustCompile(`(?i)^(\d{1,2})x(\d{2,3})$`)
	seasonOnly = regexp.MustCompile(`(?i)^s(\d{1,2})$`)
	number     = regexp.MustCompile(`^\d{1,2}$`)
	yearWord   = regexp.MustCompile(`^(19|20)\d{2}$`)
	// technical words are signs that the title is over.
	technical = regexp.MustCompile(`(?i)^((2160|1440|1080|720|576|480)[pi]|4k|uhd|web|web-?dl|web-?rip|blu-?ray|bd-?rip|br-?rip|` +
		`hd-?tv|dvd-?rip|hd-?rip|remux|[xh]\.?26[45]|hevc|xvid|vostfr|truefrench|vff|vfq|vf2|hdr10?|multi)([-+].*)?$`)
)

const keptDot = "\x01"

// Title is a readable name for a file: "The.Bear.S03E01.1080p.WEB.H264-GRP.mkv" is
// "The Bear S03E01". What is not understood is given as it is, without its extension.
func Title(path string) string {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if short := label.ReplaceAllString(name, ""); short != "" {
		name = short
	}
	words := strings.Fields(strings.Map(unbracket, spaced(name)))
	end, more := len(words), ""
	for i := range words {
		if found, _ := numberOf(words, i); found != "" {
			end, more = i, found
			break
		}
		if i > 0 && technical.MatchString(words[i]) {
			end = i
			break
		}
	}
	// The last one before the rest: Blade Runner 2049 is from 2017. The first word is a
	// title: 1917.
	for i := end - 1; i > 0; i-- {
		if yearWord.MatchString(words[i]) && words[i] <= time.Now().AddDate(1, 0, 0).Format("2006") {
			more = strings.TrimSpace("(" + words[i] + ") " + more)
			end = i
			break
		}
	}
	if end == len(words) {
		return cmp.Or(spaced(name), name)
	}
	title := strings.TrimRight(strings.Join(words[:end], " "), " -_")
	if title == "" {
		return name
	}
	first, size := utf8.DecodeRuneInString(title)
	return strings.TrimSpace(string(unicode.ToUpper(first)) + title[size:] + " " + more)
}

func unbracket(r rune) rune {
	if strings.ContainsRune("[](){}", r) {
		return ' '
	}
	return r
}

// spaced replaces the dots and the underscores that stand for spaces.
func spaced(name string) string {
	text := initials.ReplaceAllStringFunc(name, func(found string) string {
		return strings.ReplaceAll(found, ".", keptDot) + " "
	})
	text = strings.ReplaceAll(text, "_", " ")
	if spacedOut.MatchString(name) { // a dot before a space is one of the title: Mr. Robot
		text = joining.ReplaceAllString(text, "$1 $2")
	} else {
		text = strings.ReplaceAll(text, ".", " ")
	}
	return strings.Join(strings.Fields(strings.ReplaceAll(text, keptDot, ".")), " ")
}

// numberOf reads the season and the episode at a word: "S03E01", "S03E01-E02" or
// "S03". It returns how many words that takes.
func numberOf(words []string, i int) (string, int) {
	word, next := words[i], ""
	if i+1 < len(words) {
		next = words[i+1]
	}
	if found := episode.FindStringSubmatch(word + next); found != nil && seasonOnly.MatchString(word) {
		return "S" + two(found[1]) + "E" + two(found[2]), 2
	}
	if found := episode.FindStringSubmatch(word); found != nil {
		text := "S" + two(found[1]) + "E" + two(found[2])
		if found[3] != "" {
			text += "-E" + two(found[3])
		}
		return text, 1
	}
	if found := crossed.FindStringSubmatch(word); found != nil {
		return "S" + two(found[1]) + "E" + two(found[2]), 1
	}
	if found := seasonOnly.FindStringSubmatch(word); found != nil && i > 0 {
		return "S" + two(found[1]), 1
	}
	if lower := strings.ToLower(word); i > 0 && (lower == "saison" || lower == "season") && number.MatchString(next) {
		return "S" + two(next), 2
	}
	return "", 0
}

func two(digits string) string {
	if len(digits) < 2 {
		return "0" + digits
	}
	return digits
}
