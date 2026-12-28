package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
)

const (
	// pageCache is what Chromium keeps of the streams and the pages, at most: it holds
	// itself to it, once told.
	pageCache = 256 << 20
	// cacheLimit is for each folder below, looked at when the player starts. Nothing
	// tells Chromium how much compiled code to keep, and the player of Twitch has a lot.
	cacheLimit = 512 << 20
	discarded  = "discarded-"
)

// cacheFolders are only copies, made again when needed. Sign-ins and choices are elsewhere.
var cacheFolders = []string{"Cache", "Code Cache"}

func cacheArgument() string { return "--disk-cache-size=" + strconv.Itoa(pageCache) }

// trimCache sets aside the caches of a web view that are too large, before it opens.
// clean then deletes them, which may take a while. A cache in use cannot be moved: it
// stays whole, for the next time.
func trimCache(webview string, limit int64) (clean func() error, err error) {
	for _, name := range cacheFolders {
		folder := filepath.Join(webview, "EBWebView", "Default", name)
		size, sizeErr := folderSize(folder)
		if sizeErr != nil {
			err = errors.Join(err, sizeErr)
			continue
		}
		if size <= limit {
			continue
		}
		aside, asideErr := os.MkdirTemp(webview, discarded)
		if asideErr == nil {
			asideErr = os.Rename(folder, filepath.Join(aside, name))
		}
		err = errors.Join(err, asideErr)
	}
	return func() error {
		// Those of a player closed before the end, too.
		old, err := filepath.Glob(filepath.Join(webview, discarded+"*"))
		for _, folder := range old {
			err = errors.Join(err, os.RemoveAll(folder))
		}
		return err
	}, err
}

// folderSize is 0 without a folder.
func folderSize(folder string) (total int64, err error) {
	err = filepath.WalkDir(folder, func(_ string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() {
			var info fs.FileInfo
			if info, err = entry.Info(); err == nil {
				total += info.Size()
			}
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	})
	return total, err
}
