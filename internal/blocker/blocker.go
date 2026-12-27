// Package blocker recognises requests for advertisements and trackers. It is asked for
// everything that a page loads, so it only cuts names at their dots and looks for a few
// words: no expression, no list to go through.
package blocker

import (
	_ "embed"
	"net/url"
	"strings"
	"sync"
)

//go:embed hosts.txt
var embedded string

// words are parts of paths that only advertisements have, whoever serves them.
var words = []string{
	"/pagead/", "/adsbygoogle", "/gampad/", "/prebid", "/adserver/", "/ad_iframe", "/adframe.",
	"/ads.js", "/ima3.js", "/smartad.", "/openads/", "/matomo.js", "/piwik.js",
}

// List is a set of servers, with all that is below them.
type List struct{ hosts map[string]struct{} }

// Default is the list that comes with the program.
var Default = sync.OnceValue(func() *List { return Parse(embedded) })

// Parse reads a list: a name a line, after an address or not, as a hosts file has.
func Parse(text string) *List {
	l := &List{hosts: make(map[string]struct{})}
	for line := range strings.Lines(text) {
		line, _, _ = strings.Cut(line, "#")
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		// A single word would block whole countries.
		if name := strings.ToLower(fields[len(fields)-1]); strings.Contains(name, ".") && name != "0.0.0.0" {
			l.hosts[name] = struct{}{}
		}
	}
	return l
}

// find returns the listed name that covers a host, or "".
func (l *List) find(host string) string {
	for name, more := host, true; more; _, name, more = strings.Cut(name, ".") {
		if _, found := l.hosts[name]; found {
			return name
		}
	}
	return ""
}

// Blocks tells whether to refuse a request made by a page. What the site of the page
// serves itself always comes, or one could not visit those of the list.
func (l *List) Blocks(address, page string) bool {
	host, path := split(address)
	if host == "" {
		return false
	}
	if name := l.find(host); name != "" {
		site, _ := split(page)
		return !below(site, name)
	}
	for _, word := range words {
		if strings.Contains(path, word) {
			site, _ := split(page)
			return site != host
		}
	}
	return false
}

func below(host, name string) bool {
	return host == name || strings.HasSuffix(host, "."+name)
}

// split gives the host and the path of an address, quickly for the usual ones.
func split(address string) (host, path string) {
	rest, found := strings.CutPrefix(address, "https://")
	if !found {
		if rest, found = strings.CutPrefix(address, "http://"); !found {
			return "", ""
		}
	}
	end := strings.IndexAny(rest, "/?#")
	if end < 0 {
		end = len(rest)
	}
	host, path = rest[:end], rest[end:]
	if strings.ContainsAny(host, "@:[") {
		u, err := url.Parse(address)
		if err != nil {
			return "", ""
		}
		host = u.Hostname()
	}
	path, _, _ = strings.Cut(path, "?")
	return strings.ToLower(host), path
}
