package update

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// NotesName is the file of a release that says what is new. It is apart: older
// versions refuse a longer description.
const NotesName = "tivilauncher-notes.json"

const (
	maxNotes = 64 << 10
	maxLines = 20
)

// Notes say what is new, a line for each thing, by language.
type Notes map[string][]string

// headings of the languages, in the text of a release.
var headings = map[string]string{"## Français": "fr", "## English": "en"}

// ParseNotes reads the Markdown of a release, in docs/releases. A line that starts with
// two spaces goes on with the one above.
func ParseNotes(text string) (Notes, error) {
	notes, language := Notes{}, ""
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n ")
		switch lines := notes[language]; {
		case strings.HasPrefix(line, "#"):
			language = headings[line]
		case language == "" || line == "":
		case strings.HasPrefix(line, "- "):
			notes[language] = append(lines, line[2:])
		case strings.HasPrefix(line, "  ") && len(lines) > 0:
			lines[len(lines)-1] += " " + strings.TrimSpace(line)
		default:
			return nil, fmt.Errorf("release notes: %q is not in a list", line)
		}
	}
	for heading, language := range headings {
		if n := len(notes[language]); n == 0 || n > maxLines {
			return nil, fmt.Errorf("release notes: %d lines under %q, expected 1 to %d", n, heading, maxLines)
		}
	}
	return notes, nil
}

// signedNotes are what is published. Text is signed as it is, with the version, or the
// notes of a release could be passed off as those of another.
type signedNotes struct {
	Text      string `json:"text"`
	Signature []byte `json:"signature"`
}

func notesMessage(version, text string) []byte {
	return []byte("tivilauncher notes\n" + version + "\n" + text)
}

// SignNotes returns the content of NotesName.
func SignNotes(version string, notes Notes, key ed25519.PrivateKey) ([]byte, error) {
	text, err := json.Marshal(notes)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(signedNotes{string(text), ed25519.Sign(key, notesMessage(version, string(text)))})
	if err == nil && len(data) > maxNotes {
		err = errors.New("release notes: too long")
	}
	return data, err
}

func readNotes(data []byte, version string, key ed25519.PublicKey) (notes Notes, err error) {
	var signed signedNotes
	if err := json.Unmarshal(data, &signed); err != nil {
		return nil, fmt.Errorf("release notes: %w", err)
	}
	if len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, notesMessage(version, signed.Text), signed.Signature) {
		return nil, errors.New("the release notes are not signed with the expected key")
	}
	err = json.Unmarshal([]byte(signed.Text), &notes)
	return notes, err
}

// notes are those of a version. Older releases have none.
func (c *client) notes(ctx context.Context, version string) (Notes, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	data, err := c.get(ctx, "/download/v"+version+"/"+NotesName, maxNotes)
	if err != nil {
		return nil, err
	}
	return readNotes(data, version, c.key)
}
