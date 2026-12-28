package phone

import (
	"bytes"
	"net"
	"path/filepath"
	"testing"
	"time"
)

func TestCertificateIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cert")
	now := time.Now()
	get := func(ip string, at time.Time) []byte {
		cert, err := certificate(path, net.ParseIP(ip), at)
		if err != nil {
			t.Fatal(err)
		}
		if err := cert.Leaf.VerifyHostname(ip); err != nil {
			t.Error(err)
		}
		return cert.Certificate[0]
	}
	first := get("192.168.1.2", now)
	if !bytes.Equal(first, get("192.168.1.2", now)) {
		t.Error("not kept: the phone would warn again")
	}
	other := get("192.168.1.3", now)
	if bytes.Equal(first, other) {
		t.Error("kept for another address")
	}
	if !bytes.Equal(first, get("192.168.1.2", now)) {
		t.Error("lost by going to another address and back")
	}
	if bytes.Equal(other, get("192.168.1.3", now.Add(certificateLife))) {
		t.Error("kept after its end")
	}
}

func TestPhonesStayPaired(t *testing.T) {
	s := testService(t, &fakeHost{})
	token := s.token
	if err := s.loadToken(); err != nil || s.token != token {
		t.Errorf("forgotten: %v", err)
	}
	if err := s.Forget(); err != nil || s.token == token {
		t.Errorf("not forgotten: %v", err)
	}
	forgotten := s.token
	if err := s.loadToken(); err != nil || s.token != forgotten {
		t.Errorf("the old phones came back: %v", err)
	}
}
