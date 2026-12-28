package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTrimCache(t *testing.T) {
	webview := t.TempDir()
	profile := filepath.Join(webview, "EBWebView", "Default")
	write := func(size int, path ...string) string {
		file := filepath.Join(append([]string{profile}, path...)...)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	trim := func() {
		t.Helper()
		clean, err := trimCache(webview, 100)
		if err != nil {
			t.Fatal(err)
		}
		if err := clean(); err != nil {
			t.Fatal(err)
		}
	}
	exists := func(path string) bool {
		_, err := os.Stat(path)
		return err == nil
	}

	trim() // the very first start: no folder

	small := write(100, "Cache", "Cache_Data", "f_1")
	write(60, "Code Cache", "js", "a")
	write(60, "Code Cache", "wasm", "b")
	signIn := write(500, "Network", "Cookies")
	left := filepath.Join(webview, discarded+"1") // by a player closed too early
	if err := os.Mkdir(left, 0o700); err != nil {
		t.Fatal(err)
	}
	trim()
	if exists(filepath.Join(profile, "Code Cache")) {
		t.Error("the cache above the limit is still there")
	}
	if !exists(small) || !exists(signIn) {
		t.Error("what is small, or not a cache, is gone")
	}
	if rest, _ := filepath.Glob(filepath.Join(webview, discarded+"*")); len(rest) > 0 {
		t.Errorf("left behind: %v", rest)
	}
}
