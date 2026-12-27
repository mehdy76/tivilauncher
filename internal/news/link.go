package news

import (
	"net/netip"
	"net/url"
	"strings"
)

// reserved are ranges that are global in name only.
var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("2002::/16"),
}

// public reports whether an address is one of the internet, rather than of this
// PC or of the home network.
func public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, prefix := range reserved {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

// publicHost refuses, without asking the DNS, the names that are obviously not
// of the internet.
func publicHost(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if ip, err := netip.ParseAddr(host); err == nil {
		return public(ip)
	}
	dot := strings.LastIndexByte(host, '.')
	if dot < 0 {
		return false
	}
	switch last := host[dot+1:]; last {
	case "localhost", "local", "lan", "internal", "home", "arpa":
		return false
	default:
		// "127.1" is an address too.
		return last != "" && (last[0] < '0' || last[0] > '9')
	}
}

// web reads an http or https address, possibly relative to base, and returns ""
// for anything else.
func web(raw string, base *url.URL) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 2000 {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	if u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return ""
	}
	return u.String()
}

// reachable keeps an address that a feed gave only if it leads to the internet,
// or to the machine of the feed, at home, that the user chose.
func reachable(address string, local string) string {
	u, err := url.Parse(address)
	if err != nil || address == "" || !publicHost(u.Hostname()) && (local == "" || u.Hostname() != local) {
		return ""
	}
	return address
}

// Parameters that follow the reader rather than choose the page.
var tracking = map[string]bool{
	"fbclid": true, "gclid": true, "xtor": true, "xtref": true, "ref": true, "cmpid": true, "cmp": true,
	"mc_cid": true, "mc_eid": true, "igshid": true, "at_medium": true, "at_campaign": true, "at_format": true,
	"ns_mchannel": true, "ns_campaign": true, "ns_source": true, "ns_linkname": true, "from": true, "source": true,
}

// canonical is what makes two addresses those of one page.
func canonical(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return address
	}
	query := u.Query()
	for name := range query {
		if lower := strings.ToLower(name); tracking[lower] || strings.HasPrefix(lower, "utm_") || strings.HasPrefix(lower, "at_") {
			query.Del(name)
		}
	}
	key := strings.TrimPrefix(strings.ToLower(u.Host), "www.") + strings.TrimRight(u.EscapedPath(), "/")
	if len(query) > 0 {
		key += "?" + query.Encode()
	}
	return key
}
