package extras

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
)

// RemoteFilterVersion is the release of the driver that the setup holds. Change
// it, the size and the hash together, after a test with the remote.
const RemoteFilterVersion = "1.0.0"

// RemoteFilter is the driver that makes the remote readable. Unlike the others,
// build.ps1 downloads it, and the setup holds it.
var RemoteFilter = Extra{
	Name: "xiaomi-remote-filter",
	url: "https://github.com/mehdy76/xiaomi-remote-filter/releases/download/v" + RemoteFilterVersion +
		"/xiaomi-remote-filter-" + RemoteFilterVersion + ".zip",
	size: 63698,
	hash: "853b1c59b4048ebcb927eb332e3e1f7c01f1e7677abb5ea890c3ea6e13641a10",
}

// Fetch downloads the file to path, which must not exist, without running it.
func (e Extra) Fetch(ctx context.Context, path string) error {
	if err := e.download(ctx, newHTTPClient(), path, nil); err != nil {
		return fmt.Errorf("download %s to %s: %w", e.Name, filepath.Base(path), err)
	}
	return nil
}

// Check reports whether data is the expected file.
func (e Extra) Check(data []byte) error {
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != e.hash {
		return errors.New("not the expected file: " + e.Name)
	}
	return nil
}
