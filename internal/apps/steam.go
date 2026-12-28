package apps

import (
	"strings"
	"unicode"
)

// steamDesktop is the title of the usual window of Steam, in every language.
const steamDesktop = "Steam"

// isBigPicture tells Big Picture from the other windows of Steam. Most languages keep its
// name in the title, some with a hyphen or a no-break space. For the rest, it is the one
// that fills the screen, as the usual window can also do.
func isBigPicture(title string, fills bool) bool {
	words := strings.FieldsFunc(strings.ToLower(title), func(r rune) bool { return !unicode.IsLetter(r) })
	return strings.Contains(strings.Join(words, " "), "big picture") || fills && title != steamDesktop
}
