package phone

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"strings"
	"time"

	"tivilauncher/internal/secret"
)

const (
	certificateLife = 365 * 24 * time.Hour // Safari refuses more than 825 days
	certificateLeft = 7 * 24 * time.Hour
)

// certificate gives the same one each time, for the phone to accept it only
// once. There is one for each address, to go back to a network without a new
// warning. An old one is replaced.
func certificate(path string, ip net.IP, now time.Time) (tls.Certificate, error) {
	file := secret.File(strings.TrimSuffix(path, ".cert") + "-" + ip.String() + ".cert")
	for _, file := range []secret.File{file, secret.File(path)} { // path is the one of version 1.3.0
		// One that cannot be read is replaced.
		saved, err := file.Load()
		if err != nil || saved == nil {
			continue
		}
		cert, err := tls.X509KeyPair(saved, saved)
		if err == nil && cert.Leaf.VerifyHostname(ip.String()) == nil && now.Add(certificateLeft).Before(cert.Leaf.NotAfter) {
			return cert, nil
		}
	}
	made, err := newCertificate(ip, now)
	if err != nil {
		return tls.Certificate{}, err
	}
	if err := file.Save(made); err != nil {
		return tls.Certificate{}, err
	}
	return tls.X509KeyPair(made, made)
}

// newCertificate returns the certificate and its key, in PEM.
func newCertificate(ip net.IP, now time.Time) ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return nil, err
	}
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "TiviLauncher"},
		NotBefore:    now.Add(-time.Hour), // the clock of the phone may be late
		NotAfter:     now.Add(certificateLife),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{ip},
		// Not an authority: accepting it vouches for nothing else.
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	for _, block := range []pem.Block{{Type: "CERTIFICATE", Bytes: der}, {Type: "PRIVATE KEY", Bytes: private}} {
		if err := pem.Encode(&out, &block); err != nil {
			return nil, err
		}
	}
	return out.Bytes(), nil
}
