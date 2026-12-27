package seerr

import (
	"net"
	"net/url"
	"strings"
)

const defaultPort = "5055"

// addresses are where a server may be, from what the user typed, the most likely
// first. There is none when it is not an address, or when the key would travel in
// clear over the Internet.
func addresses(typed string) []string {
	typed = strings.TrimSpace(typed)
	bare := !strings.Contains(typed, "://")
	if bare {
		typed = "//" + typed
	}
	u, err := url.Parse(typed)
	if err != nil || u.Hostname() == "" || u.User != nil {
		return nil
	}
	local := isLocal(u.Hostname())
	switch {
	case bare && local:
		u.Scheme = "http"
	case bare:
		u.Scheme = "https"
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !local) {
		return nil
	}
	u.RawQuery, u.Fragment = "", ""
	u.Path, u.RawPath = strings.TrimRight(u.Path, "/"), ""
	if u.Port() != "" || !local || !bare {
		return []string{u.String()}
	}
	alone := u.String()
	u.Host += ":" + defaultPort
	return []string{u.String(), alone}
}

func isLocal(host string) bool {
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate()
	}
	return !strings.Contains(host, ".") || strings.HasSuffix(host, ".local")
}
