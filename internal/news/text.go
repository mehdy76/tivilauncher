package news

import (
	"html"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	// What is never text, with its content. An unclosed one hides the rest.
	hidden = regexp.MustCompile(`(?is)<!--.*?(-->|$)|<script\b.*?(</script\s*>|$)|<style\b.*?(</style\s*>|$)`)
	// Tags that separate words.
	breaks = regexp.MustCompile(`(?i)</?(p|br|div|li|ul|ol|h[1-6]|tr|td|blockquote|figure|figcaption)\b[^<>]*>`)
	tags   = regexp.MustCompile(`</?[a-zA-Z!][^<>]*>?`)
	// What WordPress and others add under each summary.
	boilerplate = regexp.MustCompile(`(?i)\s*(L[’']article .{1,200} est apparu en premier sur .*|The post .{1,200} appeared first on .*|\[(…|\.\.\.)\]|(Lire la suite|Lire l[’']article|Continue reading|Read more)\s*(\.\.\.|…|→)?)$`)
)

// plain turns a piece of HTML into one line of text.
func plain(s string) string {
	s = hidden.ReplaceAllString(s, " ")
	s = breaks.ReplaceAllString(s, " ")
	s = tags.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		// Controls, and what turns the direction of the text around.
		case unicode.IsControl(r), r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069, r == 0xAD, r == utf8.RuneError:
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r == ' ' }), " ")
}

// summarize is plain, without what follows the text, and cut.
func summarize(s string, max int) string {
	return cut(boilerplate.ReplaceAllString(plain(s), ""), max)
}

// cut shortens at a word, and says so.
func cut(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	short := string(runes[:max])
	if i := strings.LastIndexByte(short, ' '); i > len(short)/2 {
		short = short[:i]
	}
	return strings.TrimRight(short, " ,;:.-–—") + "…"
}
