package news

import (
	"regexp"
	"strings"
	"time"
)

// Feeds write dates in many ways, some of them wrong. They are first brought to
// "2 Jan 2006 15:04:05 -0700", then read.
var (
	dayName = regexp.MustCompile(`^\p{L}+\.?,?\s+`)
	zone    = regexp.MustCompile(`\s*\b(GMT|UTC|UT|Z|EST|EDT|CST|CDT|MST|MDT|PST|PDT|BST|CET|CEST)$`)
	isoTime = regexp.MustCompile(`\dT\d`)
	offset  = regexp.MustCompile(`\s*(?:GMT|UTC)?([+-])(\d\d):?(\d\d)$`)
	months  = strings.NewReplacer(
		"janvier", "Jan", "février", "Feb", "fevrier", "Feb", "mars", "Mar", "avril", "Apr", "mai", "May", "juin", "Jun",
		"juillet", "Jul", "août", "Aug", "aout", "Aug", "septembre", "Sep", "octobre", "Oct", "novembre", "Nov", "décembre", "Dec", "decembre", "Dec", //nolint:misspell // French without its accent
		"janv.", "Jan", "févr.", "Feb", "avr.", "Apr", "juil.", "Jul", "sept.", "Sep", "oct.", "Oct", "nov.", "Nov", "déc.", "Dec",
		"January", "Jan", "February", "Feb", "March", "Mar", "April", "Apr", "June", "Jun", "July", "Jul",
		"August", "Aug", "September", "Sep", "October", "Oct", "November", "Nov", "December", "Dec", "Sept ", "Sep ",
	)
	zones = map[string]string{
		"GMT": "+0000", "UTC": "+0000", "UT": "+0000", "Z": "+0000", "EST": "-0500", "EDT": "-0400", "CST": "-0600",
		"CDT": "-0500", "MST": "-0700", "MDT": "-0600", "PST": "-0800", "PDT": "-0700", "BST": "+0100", "CET": "+0100", "CEST": "+0200",
	}
)

var layouts = []string{
	"2 Jan 2006 15:04:05 -0700", "2 Jan 2006 15:04 -0700", "2 Jan 06 15:04:05 -0700", "2 Jan 06 15:04 -0700",
	"2 Jan 2006 15:04:05", "2 Jan 2006 15:04", "2 Jan 2006", "Jan 2, 2006 15:04:05 -0700", "Jan 2, 2006",
	"2006-01-02T15:04:05.999999999Z07:00", "2006-01-02T15:04:05.999999999-0700", "2006-01-02T15:04Z07:00",
	"2006-01-02T15:04:05.999999999", "2006-01-02T15:04",
	"2006-01-02 15:04:05.999999999 -0700", "2006-01-02 15:04:05.999999999Z07:00", "2006-01-02 15:04:05",
	"2006-01-02", "02/01/2006 15:04:05", "02/01/2006",
}

// parseDate returns the zero time for what it cannot read. A date without a zone
// is taken as universal time.
func parseDate(s string) time.Time {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" || len(s) > 64 {
		return time.Time{}
	}
	if s[0] < '0' || s[0] > '9' {
		s = dayName.ReplaceAllStringFunc(s, func(word string) string {
			// "Jan 2, 2006" starts with a month, not a day.
			if strings.HasSuffix(strings.TrimSpace(word), ",") || len(strings.TrimRight(word, " .")) > 3 {
				return ""
			}
			if _, err := time.Parse("Jan", strings.TrimSpace(word)); err == nil {
				return word
			}
			return ""
		})
		s = months.Replace(s)
	} else if !strings.Contains(s, "-") {
		s = months.Replace(s)
	}
	if m := zone.FindStringSubmatch(s); m != nil && !isoTime.MatchString(s) {
		s = strings.TrimSuffix(s, m[0]) + " " + zones[m[1]]
	} else if strings.Contains(s, " ") {
		s = offset.ReplaceAllString(s, " $1$2$3")
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil && t.Year() > 1990 {
			return t.UTC()
		}
	}
	return time.Time{}
}
