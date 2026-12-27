package news

import (
	"context"
	"errors"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Why an address cannot be added.
var (
	ErrInvalid     = errors.New("not an address")
	ErrUnreachable = errors.New("no answer")
	ErrNone        = errors.New("no feed there")
	ErrKnown       = errors.New("already a source")
)

const maxCandidates = 4

var (
	linkTag    = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	linkFields = regexp.MustCompile(`(?is)\s(rel|type|href)\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)`)
)

// alternates are the feeds that a page tells about.
func alternates(page []byte, base *url.URL) []string {
	var found []string
	for _, tag := range linkTag.FindAllString(string(page), 500) {
		fields := map[string]string{}
		for _, m := range linkFields.FindAllStringSubmatch(tag, -1) {
			fields[strings.ToLower(m[1])] = strings.Trim(m[2], `"'`)
		}
		kind := strings.ToLower(fields["type"])
		if !strings.EqualFold(fields["rel"], "alternate") || kind != "application/rss+xml" && kind != "application/atom+xml" {
			continue
		}
		address := web(strings.ReplaceAll(fields["href"], "&amp;", "&"), base)
		// Comments are not news.
		if address != "" && !strings.Contains(address, "comments") && len(found) < maxCandidates {
			found = append(found, address)
		}
	}
	return found
}

// found is a feed that was just read.
type found struct {
	source Custom
	data   feedData
}

// typed reads what the user wrote, without a scheme most of the time.
func typed(address string) (tries []*url.URL) {
	address = strings.TrimSpace(address)
	if address == "" || strings.ContainsAny(address, " \t\n") {
		return nil
	}
	schemes := []string{""}
	if !strings.Contains(address, "://") {
		schemes = []string{"https://", "http://"}
	}
	for _, scheme := range schemes {
		full := web(scheme+address, nil)
		if u, err := url.Parse(full); err == nil && full != "" && (strings.Contains(u.Hostname(), ".") || u.Port() != "" || u.Hostname() == "localhost") {
			tries = append(tries, u)
		}
	}
	return tries
}

// discover reads the feed of an address, which may be that of a site.
func (s *Service) discover(ctx context.Context, address string) (found, error) {
	tries := typed(address)
	if len(tries) == 0 {
		return found{}, ErrInvalid
	}
	for _, u := range tries {
		ctx := allowHome(ctx, u)
		got, err := get(ctx, s.client, u.String(), "", "")
		if err != nil {
			s.log.Info("no answer from a new source", "error", err)
			continue
		}
		local := homeHost(u)
		if f, err := s.newSource(got, u.String(), local); err == nil {
			return f, nil
		}
		for _, candidate := range alternates(toUTF8(got.body, got.contentType), got.url) {
			next, err := url.Parse(candidate)
			if err != nil || reachable(candidate, local) == "" {
				continue
			}
			answer, err := get(ctx, s.client, candidate, "", "")
			if err != nil {
				continue
			}
			if next.Host != u.Host {
				local = ""
			}
			if f, err := s.newSource(answer, candidate, local); err == nil {
				return f, nil
			}
		}
		return found{}, ErrNone
	}
	return found{}, ErrUnreachable
}

// homeHost is the name of the machine of an address when it is at home, else "".
func homeHost(u *url.URL) string {
	host := u.Hostname()
	if !publicHost(host) {
		return host
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ips, _ := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	for _, ip := range ips {
		if !public(ip) {
			return host
		}
	}
	return ""
}

// newSource makes a source of an answer, if it is a feed with something in it.
func (s *Service) newSource(got answer, address, local string) (found, error) {
	base, err := url.Parse(address)
	if err != nil {
		return found{}, err
	}
	doc, err := parse(got.body, got.contentType, got.url, local, s.now())
	if err != nil {
		return found{}, err
	}
	if len(doc.items) == 0 {
		return found{}, errNotFeed
	}
	name := doc.title
	if name == "" {
		name = strings.TrimPrefix(base.Hostname(), "www.")
	}
	return found{
		source: Custom{Name: name, URL: address, Local: local != ""},
		data:   feedData{URL: address, ETag: got.etag, Modified: got.modified, Items: doc.items},
	}, nil
}
