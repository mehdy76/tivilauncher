package browser

import (
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
)

// engines look for what is not an address. None of them follows people.
var engines = map[string]string{
	"duckduckgo": "https://duckduckgo.com/?q=",
	"qwant":      "https://www.qwant.com/?q=",
	"startpage":  "https://www.startpage.com/do/search?q=",
	"brave":      "https://search.brave.com/search?q=",
}

// Engines are their names, the default one first.
var Engines = []string{DefaultEngine, "qwant", "startpage", "brave"}

// DefaultEngine is the one used when the settings name none, or an unknown one.
const DefaultEngine = "duckduckgo"

const maxAddress = 2048

// name.tld, with a port and a path if any.
var looksLikeSite = regexp.MustCompile(`^(?i)([\p{L}\d]([\p{L}\d-]*[\p{L}\d])?\.)+\p{L}{2,}(:\d{1,5})?([/?#]\S*)?$`)

// Address turns what the user typed into the address to open: that of a site, or that
// of a search. It returns "" when there is nothing to open.
func Address(text, engine string) string {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > maxAddress {
		return ""
	}
	if ValidSite(text) {
		return text
	}
	host, _, _ := strings.Cut(text, "/")
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	if ip, err := netip.ParseAddr(host); err == nil && ip.Is4() && ValidSite("http://"+text) {
		return "http://" + text // something at home
	}
	if looksLikeSite.MatchString(text) && ValidSite("https://"+text) {
		return "https://" + text
	}
	search := engines[engine]
	if search == "" {
		search = engines[DefaultEngine]
	}
	return search + url.QueryEscape(text)
}

// ValidSite tells whether the browser may open an address: it must be one of the web,
// without a password in it, and not lead to a program of this PC.
func ValidSite(address string) bool {
	u, err := url.Parse(address)
	return err == nil && len(address) <= maxAddress && (u.Scheme == "https" || u.Scheme == "http") &&
		u.Hostname() != "" && u.User == nil && !ThisPC(u.Hostname())
}

// ThisPC tells whether a name leads to this PC, where programs listen that no page
// has to know.
func ThisPC(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip, err := netip.ParseAddr(strings.Trim(host, "[]"))
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsUnspecified()
}

// Host is the name of the site of an address, without what most of them put before.
func Host(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

// Hue is a colour for a site, always the same one, from 0 to 359.
func Hue(address string) int {
	hue := uint32(2166136261)
	for _, b := range []byte(Host(address)) {
		hue = (hue ^ uint32(b)) * 16777619
	}
	return int(hue % 360)
}
