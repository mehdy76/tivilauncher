package secret

import (
	"errors"
	"io/fs"
	"os"
)

// File is the path of an encrypted file.
type File string

// Delete forgets the secret. It succeeds when there is none.
func (f File) Delete() error {
	if err := os.Remove(string(f)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
