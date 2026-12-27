package qbittorrent

import (
	"context"
	"encoding/json"
	"strings"

	"tivilauncher/internal/module"
)

// kept is what the encrypted file holds.
type kept struct {
	// The address is there too, for the password never to go to another server: both
	// files are not written at the same time.
	account
	// Stopped is why the server refused it. Starting the launcher again must not
	// try again: a few times are enough to be banned.
	Stopped string `json:"stopped,omitempty"`
}

func load(secret module.Secret) (k kept, err error) {
	data, err := secret.Load()
	if err != nil || len(data) == 0 {
		return kept{}, err
	}
	err = json.Unmarshal(data, &k)
	return k, err
}

func (k kept) save(secret module.Secret) error {
	if k.User == "" {
		return secret.Delete()
	}
	data, err := json.Marshal(k)
	if err != nil {
		return err
	}
	return secret.Save(data)
}

// User is the one kept for this address, or "".
func User(secret module.Secret, address string) string {
	if k, err := load(secret); err == nil && k.URL == address {
		return k.User
	}
	return ""
}

// Login is what the user enters.
type Login struct {
	URL      string  `json:"url"`
	User     string  `json:"user"`
	Password *string `json:"password"` // nil for the one that is kept
}

// Connect keeps a login if it works, and returns why it cannot, or "". save keeps
// the completed address, which goes in the settings.
func Connect(ctx context.Context, secret module.Secret, l Login, save func(address string) error) string {
	_, _, err := connect(ctx, secret, l, save)
	return reasonOf(err)
}

func connect(ctx context.Context, secret module.Secret, l Login, save func(address string) error) (*client, []torrent, error) {
	address, err := Address(l.URL)
	if err != nil {
		return nil, nil, &failure{Invalid, err}
	}
	a := account{URL: address, User: strings.TrimSpace(l.User)}
	switch {
	case a.User == "":
	case l.Password != nil:
		a.Password = *l.Password
	default:
		if k, err := load(secret); err == nil && k.URL == address { // else nothing is sent
			a.Password = k.Password
		}
	}
	c := newClient(a, "")
	list, err := c.torrents(ctx)
	if err != nil {
		return nil, nil, err
	}
	before, _ := secret.Load()
	if err := (kept{account: a}).save(secret); err != nil {
		return nil, nil, &failure{Failed, err}
	}
	if err := save(address); err != nil {
		if len(before) > 0 { // it goes with the address that stays
			_ = secret.Save(before)
		} else {
			_ = secret.Delete()
		}
		return nil, nil, &failure{Failed, err}
	}
	return c, list, nil
}
