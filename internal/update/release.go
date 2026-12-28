// Package update finds, verifies and downloads new versions of TiviLauncher. What it
// downloads ends up running elevated: only the signature makes it trusted, not
// the place it comes from.
package update

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed" // for the public key
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Format is what a release holds for one system. All of them are published together,
// signed with the same key.
type Format struct {
	Manifest string // name of its description
	Archive  string // name of what it describes, once downloaded
	// published is the name of the archive on GitHub.
	published func(version string) string
	// header starts what is signed: a file for one system cannot pass for one of another.
	header string
	check  func(archive []byte) error
}

// Windows must never change: the programs already installed only know these names, and
// this signature. They do not see the other files of a release.
var Windows = Format{
	Manifest: "tivilauncher.json", Archive: "tivilauncher.zip",
	published: func(string) string { return "tivilauncher.zip" },
	header:    "tivilauncher release",
	check: func(archive []byte) error {
		_, err := Unpack(archive)
		return err
	},
}

// Linux is a package for Debian and Ubuntu.
var Linux = Format{
	Manifest: "tivilauncher-linux.json", Archive: "tivilauncher.deb",
	published: PackageFile,
	header:    "tivilauncher linux release",
	check: func(archive []byte) error {
		if !bytes.HasPrefix(archive, []byte("!<arch>\ndebian-binary")) {
			return errors.New("not a Debian package")
		}
		return nil
	},
}

// PackageFile is the name of the package of a version.
func PackageFile(version string) string { return "tivilauncher_" + version + "_amd64.deb" }

const (
	maxManifest = 4 << 10
	maxArchive  = 200 << 20
)

// Repository is where releases are published, on GitHub.
const Repository = "mehdy76/tivilauncher"

// Version is set by build.ps1 and build.sh. A development build has none and never updates.
var Version = "dev"

// release.pub is written by "tivilauncher-release keygen", and empty until then.
//
//go:embed release.pub
var publicKeyText string

func publicKey() ed25519.PublicKey {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(publicKeyText))
	if err != nil || len(key) != ed25519.PublicKeySize {
		return nil
	}
	return key
}

// Enabled reports whether this build can update itself.
func Enabled() bool {
	_, err := parseVersion(Version)
	return err == nil && publicKey() != nil
}

// Manifest describes a release. The signature covers the version too, or an old
// release could be passed off as a new one.
type Manifest struct {
	Version   string `json:"version"`
	SHA256    string `json:"sha256"`
	Signature []byte `json:"signature"`
}

func (f Format) message(m Manifest) []byte {
	return []byte(f.header + "\n" + m.Version + "\n" + m.SHA256 + "\n")
}

// Sign describes an archive.
func (f Format) Sign(version string, archive []byte, key ed25519.PrivateKey) (Manifest, error) {
	if _, err := parseVersion(version); err != nil {
		return Manifest{}, err
	}
	sum := sha256.Sum256(archive)
	m := Manifest{Version: version, SHA256: hex.EncodeToString(sum[:])}
	m.Signature = ed25519.Sign(key, f.message(m))
	return m, nil
}

func (f Format) parse(data []byte, key ed25519.PublicKey) (m Manifest, err error) {
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("release description: %w", err)
	}
	// Verify panics on a key of the wrong size.
	if len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, f.message(m), m.Signature) {
		return Manifest{}, errors.New("the release is not signed with the expected key")
	}
	if _, err := parseVersion(m.Version); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

func (m Manifest) matches(archive []byte) bool {
	sum := sha256.Sum256(archive)
	return hex.EncodeToString(sum[:]) == m.SHA256
}

// Load returns the programs of the release for Windows in dir, by name. Everything is
// checked in memory, because other programs can write in dir meanwhile.
func Load(dir string) (version string, files map[string][]byte, err error) {
	return load(dir, publicKey(), Version)
}

func load(dir string, key ed25519.PublicKey, current string) (string, map[string][]byte, error) {
	description, err := readFile(filepath.Join(dir, Windows.Manifest), maxManifest)
	if err != nil {
		return "", nil, err
	}
	m, err := Windows.parse(description, key)
	if err != nil {
		return "", nil, err
	}
	if !Newer(m.Version, current) {
		return m.Version, nil, fmt.Errorf("%s is not newer than %s", m.Version, current)
	}
	archive, err := readFile(filepath.Join(dir, Windows.Archive), maxArchive)
	if err != nil {
		return m.Version, nil, err
	}
	if !m.matches(archive) {
		return m.Version, nil, errors.New("the archive is not the one that was signed")
	}
	files, err := Unpack(archive)
	return m.Version, files, err
}

// The release may hold programs that this version does not know, but nothing else.
var programName = regexp.MustCompile(`^tivilauncher[a-z-]*\.exe$`)

// Unpack returns the programs of an archive, by name.
func Unpack(archive []byte) (map[string][]byte, error) {
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, err
	}
	files := make(map[string][]byte)
	for _, entry := range reader.File {
		if !programName.MatchString(entry.Name) {
			return nil, fmt.Errorf("unexpected file %q in the release", entry.Name)
		}
		file, err := entry.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(file)
		if err = errors.Join(err, file.Close()); err != nil {
			return nil, fmt.Errorf("%s: %w", entry.Name, err)
		}
		files[entry.Name] = data
	}
	if len(files) == 0 {
		return nil, errors.New("empty release")
	}
	return files, nil
}

// Pack is the opposite of Unpack.
func Pack(files map[string][]byte) ([]byte, error) {
	var out bytes.Buffer
	writer := zip.NewWriter(&out)
	for name, data := range files {
		file, err := writer.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := file.Write(data); err != nil {
			return nil, err
		}
	}
	err := writer.Close()
	return out.Bytes(), err
}

func readFile(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return readAll(file, limit)
}

func readAll(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = errors.New("larger than expected")
	}
	return data, err
}

type version [3]int

func parseVersion(s string) (v version, err error) {
	parts := strings.Split(s, ".")
	if len(parts) != len(v) {
		return v, fmt.Errorf("version %q is not like 1.2.3", s)
	}
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 31)
		if err != nil || strconv.FormatUint(n, 10) != part {
			return v, fmt.Errorf("version %q is not like 1.2.3", s)
		}
		v[i] = int(n)
	}
	return v, nil
}

// Newer compares two versions. An invalid one is newer than nothing.
func Newer(a, b string) bool {
	left, errA := parseVersion(a)
	right, errB := parseVersion(b)
	if errA != nil || errB != nil {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return left[i] > right[i]
		}
	}
	return false
}

// Check verifies a release the way the TV does, whatever its version.
func (f Format) Check(description, archive []byte) error {
	m, err := f.parse(description, publicKey())
	if err != nil {
		return err
	}
	if !m.matches(archive) {
		return errors.New("the archive is not the one that was signed")
	}
	return f.check(archive)
}

// Dir is where the launcher downloads releases, in its data directory.
func Dir(data string) string { return filepath.Join(data, "update") }
