package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"tivilauncher/internal/atomicfile"
	"tivilauncher/internal/modules"
)

// EditLauncher changes the file at path, which it creates if needed. It refuses
// to touch one that is not valid, before or after the change. Another program that
// changes it meanwhile waits.
func EditLauncher(path string, change func(*Launcher) error) error {
	release, err := lock(path)
	if err != nil {
		return err
	}
	defer release()
	l, err := LoadLauncher(path)
	if errors.Is(err, fs.ErrNotExist) {
		l = DefaultLauncher()
	} else if err != nil {
		return err
	}
	if err := change(&l); err != nil {
		return err
	}
	document := map[string]any{"version": Version, "ui": l.UI, "twitch": l.Twitch, "jellyfin": l.Jellyfin, "assistant": l.Assistant, "phone": l.Phone}
	for _, m := range modules.All {
		// Left out when empty: older versions do not know the latest ones.
		if settings := l.Modules[m.ID]; !reflect.DeepEqual(settings, m.Settings()) {
			document[m.ID] = settings
		}
	}
	// Left out, the list follows the defaults of later versions.
	if !reflect.DeepEqual(l.Apps, DefaultLauncher().Apps) {
		document["apps"] = l.Apps
	}
	if l.News.Sources != nil || len(l.News.Feeds) > 0 {
		document["news"] = l.News
	}
	if l.Cast != (Cast{}) {
		document["cast"] = l.Cast
	}
	if l.ShortcutsOff {
		document["shortcutsOff"] = true
	}
	if l.RemoteNoise != "" {
		document["remoteNoise"] = l.RemoteNoise
	}
	if l.Gibbon != "" {
		document["gibbon"] = l.Gibbon
	}
	if l.Scream != "" {
		document["scream"] = l.Scream
	}
	if l.AutoUpdate {
		document["autoUpdate"] = true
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
	if err := keepFirst(path); err != nil {
		return err
	}
	return atomicfile.Write(path, append(data, '\n'))
}

// BackupName is the file as it was before the launcher first changed it.
const BackupName = "launcher.backup.json"

// keepFirst copies the file once. An older version refuses what this one may write:
// going back to it takes putting this copy in place.
func keepFirst(path string) error {
	backup := filepath.Join(filepath.Dir(path), BackupName)
	if _, err := os.Stat(backup); err == nil {
		return nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return atomicfile.Write(backup, data)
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
