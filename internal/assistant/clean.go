package assistant

import (
	"regexp"
	"strings"
)

// Models write Markdown and reasoning even when told not to.
var (
	reasoning = regexp.MustCompile(`(?is)<(think|thinking|reasoning)>.*?(</(think|thinking|reasoning)>|$)`)
	orphanEnd = regexp.MustCompile(`(?is)^.*?</(think|thinking|reasoning)>`)
	partial   = regexp.MustCompile(`</?[a-zA-Z]{0,9}$`)
	fence     = regexp.MustCompile("(?m)^[ \t]*```.*$")
	rule      = regexp.MustCompile(`(?m)^[ \t|:]*(-{3,}|\*{3,}|_{3,})[ \t|:-]*$`)
	heading   = regexp.MustCompile(`(?m)^[ \t]*(#{1,6}|>)[ \t]+`)
	bullet    = regexp.MustCompile(`(?m)^[ \t]*[-*+][ \t]+`)
	link      = regexp.MustCompile(`!?\[([^\]\n]*)\]\([^)\n]*\)`)
	// A single star or underscore around words, but not a multiplication.
	emphasis = regexp.MustCompile(`(^|[^\p{L}\p{N}*_])[*_]([^*_\s](?:[^*_\n]*[^*_\s])?)[*_]($|[^\p{L}\p{N}*_])`)
	blank    = regexp.MustCompile(`\n[ \t]*(\n[ \t]*)+`)
	marks    = strings.NewReplacer("**", "", "__", "", "`", "", "\r", "", `$\times$`, "×")
)

// clean makes plain text of an answer, which may still be incomplete.
func clean(s string) string {
	s = reasoning.ReplaceAllString(s, "")
	s = orphanEnd.ReplaceAllString(s, "")
	s = partial.ReplaceAllString(s, "") // the start of a tag still to come
	s = fence.ReplaceAllString(s, "")
	s = rule.ReplaceAllString(s, "")
	s = heading.ReplaceAllString(s, "")
	s = bullet.ReplaceAllString(s, "• ")
	s = link.ReplaceAllString(s, "$1")
	s = marks.Replace(s)
	// Twice: two neighbours share the character between them.
	s = emphasis.ReplaceAllString(emphasis.ReplaceAllString(s, "$1$2$3"), "$1$2$3")
	s = blank.ReplaceAllString(s, "\n")
	return strings.TrimRight(strings.TrimSpace(s), " *_#")
}
