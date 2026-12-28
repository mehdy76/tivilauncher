// Package secret keeps a small secret in a file that only the account that wrote
// it can decrypt, on the same PC.
package secret

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"tivilauncher/internal/atomicfile"
	"tivilauncher/internal/folders"
)

// Linux has nothing like DPAPI without a desktop. The files are encrypted with a
// random key of the user, mixed with the identifier of the machine: a copy of the
// files to another PC cannot be read there. Unlike DPAPI, a program of the same
// user can read the key.

const (
	keyName = "secret.key"
	keySize = 32
)

var header = []byte("tvl1") // the format of the files

var machineID = "/etc/machine-id" // replaced by the tests

// Load returns nil when there is no secret.
func (f File) Load() ([]byte, error) {
	data, err := os.ReadFile(string(f))
	if errors.Is(err, fs.ErrNotExist) || (err == nil && len(data) == 0) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	box, err := open(false)
	if err == nil {
		sealed, found := bytes.CutPrefix(data, header)
		if size := box.NonceSize(); found && len(sealed) >= size {
			data, err = box.Open([]byte{}, sealed[:size], sealed[size:], header)
		} else {
			err = errors.New("not an encrypted file")
		}
	}
	if err != nil {
		return nil, fmt.Errorf("decrypt %s: %w", f, err)
	}
	return data, nil
}

// Save replaces the secret.
func (f File) Save(data []byte) error {
	box, err := open(true)
	if err != nil {
		return fmt.Errorf("encrypt: %w", err)
	}
	nonce := make([]byte, box.NonceSize())
	_, _ = rand.Read(nonce) // never fails
	out := append(bytes.Clone(header), nonce...)
	return atomicfile.Write(string(f), box.Seal(out, nonce, data, header))
}

// open prepares the encryption. Only Save makes a key.
func open(create bool) (cipher.AEAD, error) {
	machine, err := os.ReadFile(machineID)
	if err != nil {
		return nil, err
	}
	if machine = bytes.TrimSpace(machine); len(machine) == 0 {
		return nil, fmt.Errorf("%s is empty", machineID)
	}
	key, err := userKey(create)
	if err != nil {
		return nil, fmt.Errorf("key: %w", err)
	}
	mixed := hmac.New(sha256.New, key)
	mixed.Write(machine)
	block, err := aes.NewCipher(mixed.Sum(nil))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func userKey(create bool) ([]byte, error) {
	data, err := folders.Data()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(data, "TiviLauncher", keyName)
	key, err := readKey(path)
	if !create || !errors.Is(err, fs.ErrNotExist) {
		return key, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	// Written apart, then linked, which never replaces: another program may be
	// making the key at the same moment, and both must end with the same one.
	next, err := os.CreateTemp(filepath.Dir(path), keyName+"-*") // mode 0600
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.Remove(next.Name()) }()
	key = make([]byte, keySize)
	_, _ = rand.Read(key)
	_, err = next.Write(key)
	if err = errors.Join(err, next.Sync(), next.Close()); err != nil {
		return nil, err
	}
	if err := os.Link(next.Name(), path); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	return readKey(path)
}

func readKey(path string) ([]byte, error) {
	key, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(key) != keySize {
		return nil, fmt.Errorf("%s is damaged", path)
	}
	// A copy or a restored backup may have opened it to others.
	return key, os.Chmod(path, 0o600)
}
