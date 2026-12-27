package video

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// extensions are those of the files that the player opens.
var extensions = strings.Fields(".mkv .mp4 .m4v .avi .mov .webm .ts .m2ts .mts .mpg .mpeg .wmv .flv .vob .ogv .3gp")

// IsVideo tells by the name of a file.
func IsVideo(name string) bool {
	return slices.Contains(extensions, strings.ToLower(filepath.Ext(name)))
}

// Neighbours returns the paths of the videos before and after one in its folder, or
// empty ones, in the order that the explorer shows.
func Neighbours(path string) (previous, next string) {
	dir, own := filepath.Split(path)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", ""
	}
	var names []string
	for _, entry := range entries {
		// What a Mac leaves next to its files starts with a dot.
		if !entry.IsDir() && IsVideo(entry.Name()) && !strings.HasPrefix(entry.Name(), ".") {
			names = append(names, entry.Name())
		}
	}
	slices.SortFunc(names, compareNames)
	at := slices.IndexFunc(names, func(name string) bool { return strings.EqualFold(name, own) })
	if at > 0 {
		previous = filepath.Join(dir, names[at-1])
	}
	if at >= 0 && at+1 < len(names) {
		next = filepath.Join(dir, names[at+1])
	}
	return previous, next
}

// compareNames puts episode 2 before episode 10.
func compareNames(a, b string) int {
	left, right := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	for len(left) > 0 && len(right) > 0 {
		if unicode.IsDigit(left[0]) && unicode.IsDigit(right[0]) {
			var m, n string
			m, left = digits(left)
			n, right = digits(right)
			if c := cmp.Or(cmp.Compare(len(m), len(n)), cmp.Compare(m, n)); c != 0 {
				return c
			}
			continue
		}
		if left[0] != right[0] {
			return cmp.Compare(left[0], right[0])
		}
		left, right = left[1:], right[1:]
	}
	return cmp.Or(cmp.Compare(len(left), len(right)), cmp.Compare(a, b))
}

// digits takes a number from the start of a name, without its leading zeros.
func digits(name []rune) (number string, rest []rune) {
	n := 0
	for n < len(name) && unicode.IsDigit(name[n]) {
		n++
	}
	return strings.TrimLeft(string(name[:n]), "0"), name[n:]
}
