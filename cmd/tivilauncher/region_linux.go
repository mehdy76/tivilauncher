package main

import (
	"os"
	"regexp"
)

var territory = regexp.MustCompile(`^[a-z]{2,3}_([A-Z]{2})([.@]|$)`)

// region returns the country of the locale, as two letters, or "" when it has none.
func region() string {
	// In the order that the C library follows.
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := os.Getenv(name); value != "" {
			if found := territory.FindStringSubmatch(value); found != nil {
				return found[1]
			}
			return ""
		}
	}
	return ""
}
