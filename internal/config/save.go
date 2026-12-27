package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"reflect"
	"strings"

	"tivilauncher/internal/atomicfile"
)

// EditLauncher changes the file at path, which it creates if needed. It refuses
// to touch one that is not valid, before or after the change.
func EditLauncher(path string, change func(*Launcher) error) error {
	l, err := LoadLauncher(path)
	if errors.Is(err, fs.ErrNotExist) {
		l = DefaultLauncher()
	} else if err != nil {
		return err
	}
	if err := change(&l); err != nil {
		return err
	}
	document := map[string]any{"version": Version, "ui": l.UI, "twitch": l.Twitch, "jellyfin": l.Jellyfin, "weather": l.Weather, "assistant": l.Assistant, "phone": l.Phone}
	// Left out, the list follows the defaults of later versions.
	if !reflect.DeepEqual(l.Apps, DefaultLauncher().Apps) {
		document["apps"] = l.Apps
	}
	if l.News.Sources != nil || len(l.News.Feeds) > 0 {
		document["news"] = l.News
	}
	if len(l.Radio.Stations) > 0 {
		document["radio"] = l.Radio
	}
	if len(l.Startup) > 0 {
		document["startup"] = l.Startup
	}
	if !reflect.DeepEqual(l.Browser, Browser{}) {
		document["browser"] = l.Browser
	}
	if len(l.Photos.Folders) > 0 {
		document["photos"] = l.Photos
	}
	data, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return err
	}
	if _, err := ParseLauncher(data); err != nil {
		return err
	}
	return atomicfile.Write(path, append(data, '\n'))
}

// Server completes an address the way people write it.
func Server(address string) (string, error) {
	address = strings.TrimSpace(address)
	if address == "" {
		return "", nil
	}
	if !strings.Contains(address, "://") {
		scheme := "https:"
		// Jellyfin only speaks http there, unless somebody set more up.
		if u, err := url.Parse("//" + address); err == nil && isLocal(u.Hostname()) {
			scheme = "http:"
		}
		address = scheme + "//" + address
	}
	// Copied from a browser.
	if u, err := url.Parse(address); err == nil {
		u.Fragment, u.RawQuery = "", ""
		if i := strings.Index(u.Path+"/", "/web/"); i >= 0 {
			u.Path = u.Path[:i]
		}
		address = strings.TrimRight(u.String(), "/")
	}
	return address, checkServer(address)
}
