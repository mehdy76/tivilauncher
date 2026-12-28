// Command tivilauncher-release prepares and signs releases. It is not installed on the TV.
package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"tivilauncher/internal/cookies"
	"tivilauncher/internal/extras"
	"tivilauncher/internal/programs"
	"tivilauncher/internal/update"
)

const (
	keyVariable   = "TIVILAUNCHER_RELEASE_KEY"
	publicKeyPath = "internal/update/release.pub"
)

const usage = `usage, from the root of the project:
  tivilauncher-release keygen                                  create the signing key, once
  tivilauncher-release pack --version 1.2.3 --bin bin --out release --notes docs/releases/1.2.3.md [--deb tivilauncher_1.2.3_amd64.deb]
                                                               sign, with the key in ` + keyVariable + `
For build.ps1, and build.sh for the last one:
  tivilauncher-release icon program.exe...   give it an icon
  tivilauncher-release bundle bin programs.zip                 pack the programs for the installer
  tivilauncher-release filter remote-filter.zip                download the driver of the remote for it
  tivilauncher-release cookies bin                             put the extension for the cookies beside the programs`

func main() {
	if err := dispatch(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "tivilauncher-release:", err)
		os.Exit(1)
	}
}

func dispatch(args []string) error {
	switch {
	case len(args) == 1 && args[0] == "keygen":
		return keygen()
	case len(args) > 1 && args[0] == "pack":
		return pack(args[1:])
	case len(args) > 0 && args[0] == "bundle":
		return bundle(args[1:])
	case len(args) == 2 && args[0] == "filter":
		return extras.RemoteFilter.Fetch(context.Background(), args[1])
	case len(args) == 2 && args[0] == "cookies":
		return cookies.Put(args[1])
	case len(args) > 1 && args[0] == "icon":
		for _, program := range args[1:] {
			if err := addIcon(program); err != nil {
				return err
			}
		}
		return nil
	}
	return errors.New(usage)
}

// keygen writes the private key outside the project, where it cannot be
// committed by mistake.
func keygen() error {
	if current, err := os.ReadFile(publicKeyPath); err != nil {
		return err
	} else if len(current) > 0 {
		return fmt.Errorf("%s already holds a key. Installed versions only accept that one: "+
			"to change it anyway, empty the file and install by hand on the TV", publicKeyPath)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	path := filepath.Join(home, "tivilauncher-release.key")
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // never over another key
	if err != nil {
		return err
	}
	_, err = file.WriteString(base64.StdEncoding.EncodeToString(private.Seed()))
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := os.WriteFile(publicKeyPath, []byte(base64.StdEncoding.EncodeToString(public)+"\n"), 0o644); err != nil {
		return err
	}
	fmt.Printf("Private key: %s\n  Put its content in the GitHub secret %s, keep a copy in a safe place, then delete it.\n"+
		"Public key: %s\n  Commit it.\n", path, keyVariable, publicKeyPath)
	return nil
}

// archive holds the programs of a directory.
func archive(bin string) ([]byte, error) {
	files := make(map[string][]byte)
	for _, name := range programs.All {
		data, err := os.ReadFile(filepath.Join(bin, name))
		if err != nil {
			return nil, err
		}
		files[name] = data
	}
	return update.Pack(files)
}

// bundle writes the content of cmd/tivilauncher-setup.
func bundle(args []string) error {
	if len(args) != 2 {
		return errors.New("expected the directory of the programs and the file to write")
	}
	data, err := archive(args[0])
	if err != nil {
		return err
	}
	return os.WriteFile(args[1], data, 0o644)
}

func pack(args []string) error {
	flags := flag.NewFlagSet("pack", flag.ContinueOnError)
	version := flags.String("version", "", "version, like 1.2.3")
	bin := flags.String("bin", "bin", "directory of the programs for Windows, empty for none")
	deb := flags.String("deb", "", "package for Linux, if any")
	out := flags.String("out", "release", "directory to create")
	text := flags.String("notes", "", "what is new, in Markdown")
	if err := flags.Parse(args); err != nil {
		return err
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(os.Getenv(keyVariable)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return fmt.Errorf("%s does not hold the content of the key file", keyVariable) // without quoting it
	}
	key := ed25519.NewKeyFromSeed(seed)
	markdown, err := os.ReadFile(*text)
	if err != nil {
		return err
	}
	notes, err := update.ParseNotes(string(markdown))
	if err != nil {
		return err
	}
	news, err := update.SignNotes(*version, notes, key)
	if err != nil {
		return err
	}
	files := map[string][]byte{update.NotesName: news}
	if *bin != "" {
		programs, err := archive(*bin)
		if err != nil {
			return err
		}
		if err := sign(files, update.Windows, update.Windows.Archive, *version, programs, key); err != nil {
			return err
		}
	}
	if *deb != "" {
		// Its own version is inside, and only root checks it on the TV.
		name := update.PackageFile(*version)
		if filepath.Base(*deb) != name {
			return fmt.Errorf("%s is not %s", *deb, name)
		}
		linux, err := os.ReadFile(*deb)
		if err != nil {
			return err
		}
		if err := sign(files, update.Linux, name, *version, linux, key); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(*out, name), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// sign adds an archive, called name, and its description to the files to publish.
func sign(files map[string][]byte, format update.Format, name, version string, archive []byte, key ed25519.PrivateKey) error {
	manifest, err := format.Sign(version, archive, key)
	if err != nil {
		return err
	}
	description, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	// What the TV would refuse must not be published.
	if err := format.Check(description, archive); err != nil {
		return fmt.Errorf("%s: %w: does the secret match %s?", name, err, publicKeyPath)
	}
	files[format.Manifest], files[name] = description, archive
	return nil
}
