// Package secret keeps a small secret in a file that only the Windows account
// that wrote it can decrypt.
package secret

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/atomicfile"
)

// File is the path of an encrypted file.
type File string

// Load returns nil when there is no secret.
func (f File) Load() ([]byte, error) {
	data, err := os.ReadFile(string(f))
	if errors.Is(err, fs.ErrNotExist) || (err == nil && len(data) == 0) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(blob(data), nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, fmt.Errorf("decrypt %s: %w", f, err)
	}
	return take(out), nil
}

// Save replaces the secret.
func (f File) Save(data []byte) error {
	var out windows.DataBlob
	if err := windows.CryptProtectData(blob(data), nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return fmt.Errorf("encrypt: %w", err)
	}
	return atomicfile.Write(string(f), take(out))
}

// Delete forgets the secret. It succeeds when there is none.
func (f File) Delete() error {
	if err := os.Remove(string(f)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func blob(data []byte) *windows.DataBlob {
	return &windows.DataBlob{Size: uint32(len(data)), Data: unsafe.SliceData(data)}
}

func take(b windows.DataBlob) []byte {
	defer func() { _, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(b.Data))) }()
	return append([]byte{}, unsafe.Slice(b.Data, b.Size)...)
}
