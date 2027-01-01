package tesla

import (
	"crypto/ecdh"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"regexp"
	"strings"
)

// kept is the secret of the module. It must never be logged, nor given to the page.
type kept struct {
	Client       string  `json:"client,omitempty"`
	ClientSecret string  `json:"clientSecret,omitempty"`
	Domain       string  `json:"domain,omitempty"`
	Key          []byte  `json:"key,omitempty"`  // what signs the orders to the car
	Base         string  `json:"base,omitempty"` // of the Fleet API
	Refresh      string  `json:"refresh,omitempty"`
	Cars         []named `json:"cars,omitempty"`
	VIN          string  `json:"vin,omitempty"`
	Car          *Car    `json:"car,omitempty"`
}

func (k kept) signedIn() bool { return k.Refresh != "" && k.VIN != "" }

// signOut forgets the account, but not what was typed.
func (k *kept) signOut() { k.Base, k.Refresh, k.Cars, k.VIN, k.Car = "", "", nil, "", nil }

func newKey() ([]byte, error) {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return key.Bytes(), nil
}

// publicPEM is the file to put on the domain.
func (k kept) publicPEM() ([]byte, error) {
	if len(k.Key) == 0 {
		return nil, errors.New("no key yet")
	}
	key, err := ecdh.P256().NewPrivateKey(k.Key)
	if err != nil {
		return nil, errors.New("the key cannot be read")
	}
	data, err := x509.MarshalPKIXPublicKey(key.PublicKey())
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: data}), nil
}

var (
	goodDomain = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)
	goodCode   = regexp.MustCompile(`^[\x21-\x7e]{8,200}$`)
)

// domainOf takes an address as well. It returns "" when it is neither.
func domainOf(typed string) string {
	typed = strings.ToLower(strings.TrimSpace(typed))
	typed = strings.TrimPrefix(strings.TrimPrefix(typed, "https://"), "http://")
	typed, _, _ = strings.Cut(typed, "/")
	if !goodDomain.MatchString(typed) {
		return ""
	}
	return typed
}
