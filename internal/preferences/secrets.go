package preferences

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"tivilauncher/internal/assistant"
	"tivilauncher/internal/config"
	"tivilauncher/internal/secret"
	"tivilauncher/internal/youtube"
)

// Keyed are the engines of the assistant that need a key.
var Keyed = []string{config.EngineClaude, config.EngineGroq}

// Secrets is the folder where they are kept, each encrypted for this account.
type Secrets string

// Reasons why a secret is refused.
const (
	SecretInvalid = "invalid"
	SecretFailed  = "failed"
)

// A key is one word of visible ASCII characters.
var keyFormat = regexp.MustCompile(`^[!-~]{8,512}$`)

// Key is the file of an engine of Keyed.
func (s Secrets) Key(engine string) secret.File {
	return secret.File(filepath.Join(string(s), assistant.KeyFile(engine)))
}

func (s Secrets) google() secret.File {
	return secret.File(filepath.Join(string(s), youtube.ClientFile))
}

// Keys tells which engines have one.
func (s Secrets) Keys() map[string]bool {
	keys := make(map[string]bool)
	for _, engine := range Keyed {
		key, err := s.Key(engine).Load() // one that cannot be read has to be entered again
		keys[engine] = err == nil && len(key) > 0
	}
	return keys
}

// SaveKey keeps the key of the user for an engine. It returns why it cannot, or "".
func (s Secrets) SaveKey(engine, key string) string {
	key = strings.TrimSpace(key)
	if !slices.Contains(Keyed, engine) || !keyFormat.MatchString(key) {
		return SecretInvalid
	}
	if s.Key(engine).Save([]byte(key)) != nil {
		return SecretFailed
	}
	return ""
}

// ForgetKey deletes it, and tells whether it is gone.
func (s Secrets) ForgetKey(engine string) bool {
	return slices.Contains(Keyed, engine) && s.Key(engine).Delete() == nil
}

// YouTube tells whether an identifier of the user is kept.
func (s Secrets) YouTube() bool {
	credentials, err := youtube.LoadCredentials(s.google())
	return err == nil && credentials.Valid()
}

// SaveYouTube keeps the identifier that the user made on Google Cloud. It returns why
// it cannot, or "".
func (s Secrets) SaveYouTube(clientID, clientSecret string) string {
	credentials := youtube.Credentials{ClientID: strings.TrimSpace(clientID), ClientSecret: strings.TrimSpace(clientSecret)}
	if !credentials.Valid() {
		return SecretInvalid
	}
	if credentials.Save(s.google()) != nil {
		return SecretFailed
	}
	return ""
}

// ForgetYouTube deletes it, and tells whether it is gone.
func (s Secrets) ForgetYouTube() bool { return s.google().Delete() == nil }
