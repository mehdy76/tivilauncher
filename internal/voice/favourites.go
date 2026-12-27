package voice

import (
	"strings"

	"tivilauncher/internal/plain"
)

// Favourite is a site that the user keeps in the browser.
type Favourite struct {
	Name    string // often the whole title of a page
	Address string
}

// titleEnds separate the name of a site from the rest of the title of its page.
var titleEnds = []string{" - ", " – ", " — ", " | ", " : ", ": ", " · "}

// names are the ways to say it: its title, and the beginning of it.
func (f Favourite) names() []string {
	short := f.Name
	for _, end := range titleEnds {
		short, _, _ = strings.Cut(short, end)
	}
	return []string{f.Name, short}
}

// host is its address without the ending: "lemonde".
func (f Favourite) host() string {
	host, _, _ := strings.Cut(strings.TrimPrefix(hostname(f.Address), "www."), ".")
	return host
}

// FavouriteNamed gives the address of the favourite that a text names.
func FavouriteNamed(text string, list []Favourite) (string, bool) {
	return favouriteNamed(words(text), list)
}

func favouriteNamed(said []word, list []Favourite) (string, bool) {
	heard := join(skip(said, siteFiller), " ")
	if heard == "" {
		return "", false
	}
	whole := join(said, "")
	for _, sounds := range []bool{false, true} { // the same spelling wins
		for _, f := range list {
			if f.host() == whole || f.host() == strings.ReplaceAll(heard, " ", "") {
				return f.Address, true
			}
			for _, name := range f.names() {
				name = join(skip(words(name), siteFiller), " ")
				if name == heard || sounds && len(name) >= 5 && plain.Sounds(name) == plain.Sounds(heard) {
					return f.Address, true
				}
			}
		}
	}
	return "", false
}
