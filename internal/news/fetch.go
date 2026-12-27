package news

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"
)

const (
	userAgent    = "TiviLauncher"
	maxBody      = 4 << 20
	maxRedirects = 5
	timeout      = 15 * time.Second
)

var errForbidden = errors.New("leads to this PC or to the home network")

// homeKey names, in a context, the one "host:port" that may be at home: the one
// that the user typed. Redirects and what a page points to may not.
type homeKey struct{}

func newClient() *http.Client {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			dialer := net.Dialer{Timeout: timeout}
			if home, _ := ctx.Value(homeKey{}).(string); home != address {
				// After the name is resolved: it may lie.
				dialer.Control = func(_, resolved string, _ syscall.RawConn) error {
					if ip, err := netip.ParseAddrPort(resolved); err != nil || !public(ip.Addr()) {
						return errForbidden
					}
					return nil
				}
			}
			return dialer.DialContext(ctx, network, address)
		},
		ForceAttemptHTTP2:   true,
		TLSHandshakeTimeout: timeout,
		// A connection is not to be reused by a feed that may not open it. One
		// request every quarter of an hour loses nothing.
		DisableKeepAlives: true,
	}
	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) > maxRedirects {
				return errors.New("too many redirects")
			}
			if r.URL.Scheme != "http" && r.URL.Scheme != "https" {
				return errForbidden
			}
			return nil
		},
	}
}

// allowHome lets requests reach the machine of an address, wherever it is.
func allowHome(ctx context.Context, address *url.URL) context.Context {
	port := address.Port()
	if port == "" {
		port = "80"
		if address.Scheme == "https" {
			port = "443"
		}
	}
	return context.WithValue(ctx, homeKey{}, net.JoinHostPort(address.Hostname(), port))
}

// answer is what a server sent.
type answer struct {
	body        []byte // nil when not modified
	contentType string
	etag        string
	modified    string
	url         *url.URL // where it came from, after the redirects
}

// get asks for an address, unless it has not changed since etag or modified.
func get(ctx context.Context, client *http.Client, address, etag, modified string) (answer, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return answer{}, err
	}
	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml;q=0.9, text/xml;q=0.9, text/html;q=0.8, */*;q=0.5")
	if etag != "" {
		request.Header.Set("If-None-Match", etag)
	}
	if modified != "" {
		request.Header.Set("If-Modified-Since", modified)
	}
	response, err := client.Do(request)
	if err != nil {
		// The address may hold the secret of a private feed: not in the logs.
		var failure *url.Error
		if errors.As(err, &failure) {
			err = failure.Err
		}
		return answer{}, err
	}
	defer response.Body.Close()
	got := answer{
		contentType: response.Header.Get("Content-Type"), url: response.Request.URL,
		etag: response.Header.Get("ETag"), modified: response.Header.Get("Last-Modified"),
	}
	switch response.StatusCode {
	case http.StatusNotModified:
		return got, nil
	case http.StatusOK:
	default:
		return answer{}, fmt.Errorf("status %d", response.StatusCode)
	}
	// What is beyond the limit is lost, and the feed is read up to there.
	got.body, err = io.ReadAll(io.LimitReader(response.Body, maxBody))
	return got, err
}
