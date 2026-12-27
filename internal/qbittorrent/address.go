package qbittorrent

import (
	"errors"
	"net"
	"net/url"
	"slices"
	"strings"
)

var errAddress = errors.New("expected an address such as http://192.168.1.10:8080, with https outside the local network")

// Address completes an address the way people write it: "nas:8080" is on the local
// network, where qBittorrent only speaks http unless somebody set more up.
func Address(text string) (string, error) {
	text = strings.TrimSpace(text)
	if !strings.Contains(text, "://") {
		u, err := url.Parse("//" + text)
		if err != nil {
			return "", errAddress
		}
		if isLocal(u.Hostname()) {
			text = "http://" + text
		} else {
			text = "https://" + text
		}
	}
	u, err := url.Parse(text)
	// The password would be sent in clear over the Internet.
	if err != nil || u.Hostname() == "" || u.User != nil || u.Scheme != "https" && (u.Scheme != "http" || !isLocal(u.Hostname())) {
		return "", errAddress
	}
	// Copied from a browser.
	u.Fragment, u.RawFragment, u.RawQuery, u.ForceQuery = "", "", "", false
	return strings.TrimRight(u.String(), "/"), nil
}

// localEndings are never those of a site of the Internet.
var localEndings = []string{".local", ".localhost", ".lan", ".home", ".home.arpa", ".internal"}

func isLocal(host string) bool {
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate()
	}
	host = strings.ToLower(host)
	return !strings.ContainsAny(host, ".:") || slices.ContainsFunc(localEndings, func(end string) bool { return strings.HasSuffix(host, end) })
}
