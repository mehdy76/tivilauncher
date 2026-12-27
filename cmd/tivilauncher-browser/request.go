package main

import (
	"errors"
	"flag"
	"net/url"
	"strings"

	"tivilauncher/internal/browser"
)

// request is what the command line asks.
type request struct {
	scale                                             int
	url, language, theme, highlight, keyboard, search string
	windowed, mute, local                             bool
	extension                                         string // folder of the one for the cookies
}

func parse(args []string) (request, error) {
	var r request
	flags := flag.NewFlagSet("tivilauncher-browser", flag.ContinueOnError)
	flags.StringVar(&r.url, "url", "", "address of the site to open")
	flags.StringVar(&r.language, "language", "fr", "language of the messages")
	flags.StringVar(&r.theme, "theme", "velvet", "theme of the menus")
	flags.StringVar(&r.highlight, "highlight", "", "how much what has the focus stands out")
	flags.IntVar(&r.scale, "scale", 0, "how large the menus are, in percent")
	flags.StringVar(&r.keyboard, "keyboard", "azerty", "arrangement of the letters")
	flags.StringVar(&r.search, "search", browser.DefaultEngine, "search engine")
	flags.BoolVar(&r.windowed, "windowed", false, "show a normal window, for development")
	flags.BoolVar(&r.mute, "mute", false, "play no sound, for development")
	flags.BoolVar(&r.local, "local", false, "with --windowed, let pages of this PC open, for tests")
	flags.StringVar(&r.extension, "extension", "", "with --windowed, folder of the extension to try")
	if err := flags.Parse(args); err != nil {
		return r, err
	}
	r.local = r.local && r.windowed
	if !r.windowed {
		r.extension = ""
	}
	if !r.allowed(r.url, false) {
		return r, errors.New("--url: expected the address of a site")
	}
	return r, nil
}

// allowed tells whether a page may show in the window, or in a frame of another one.
func (r request) allowed(address string, frame bool) bool {
	u, err := url.Parse(address)
	if err != nil {
		// What Chromium accepts and Go does not is still an address of the web, but
		// one cannot tell of which server.
		return false
	}
	switch u.Scheme {
	case "http", "https":
		return u.Hostname() != "" && (r.local || !browser.ThisPC(u.Hostname()))
	case "about", "blob", "data":
		return frame
	}
	return false
}

// private tells whether a request aims at the programs of TiviLauncher, on this PC or
// through its address at home, which the page has no business with.
func (r request) private(address string) bool {
	for _, scheme := range []string{"https://", "http://", "wss://", "ws://"} {
		rest, found := strings.CutPrefix(address, scheme)
		if !found {
			continue
		}
		u, err := url.Parse(scheme + rest[:hostEnd(rest)])
		return err != nil || !r.local && browser.ThisPC(u.Hostname()) || u.Port() == phonePort
	}
	return false
}

func hostEnd(rest string) int {
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		return i
	}
	return len(rest)
}
