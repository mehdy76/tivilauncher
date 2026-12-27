package connections

import (
	"encoding/hex"
	"encoding/xml"
	"strings"
	"unicode/utf8"
)

// DOT11_AUTH_ALGORITHM.
const (
	authOpen   = 1
	authWPAPSK = 4
	authRSNPSK = 7
	authSAE    = 9
	authOWE    = 10
)

// DOT11_CIPHER_ALGORITHM.
const (
	cipherNone = 0
	cipherTKIP = 2
)

// securityOf tells what the launcher can do with a network. WEP and the networks of
// companies are left to Windows.
func securityOf(auth, cipher uint32) Security {
	switch auth {
	case authOpen:
		if cipher == cipherNone {
			return SecurityOpen
		}
	case authOWE:
		return SecurityOpen // encrypted, without a password
	case authWPAPSK, authRSNPSK, authSAE:
		return SecurityKey
	}
	return SecurityOther
}

// checkKey tells whether Windows can accept a password: 8 to 63 characters, or a key of
// 64 hexadecimal digits.
func checkKey(password string) (kind string, ok bool) {
	if len(password) == 64 {
		_, err := hex.DecodeString(password)
		return "networkKey", err == nil
	}
	for _, r := range password {
		if r < ' ' || r > '~' {
			return "", false
		}
	}
	return "passPhrase", len(password) >= 8 && len(password) <= 63
}

// profile describes a network to Windows, in the form of its WLAN_profile schema.
func profile(name string, ssid []byte, auth, cipher uint32, password string) (string, error) {
	names := map[uint32]string{authOpen: "open", authOWE: "OWE", authWPAPSK: "WPAPSK", authRSNPSK: "WPA2PSK", authSAE: "WPA3SAE"}
	security := securityOf(auth, cipher)
	if security == SecurityOther {
		return "", Problem(Unsupported)
	}
	encryption := "AES"
	switch {
	case auth == authOpen:
		encryption = "none"
	case cipher == cipherTKIP:
		encryption = "TKIP"
	}
	var key, transition string
	if security == SecurityKey {
		kind, ok := checkKey(password)
		if !ok {
			return "", Problem(WrongKey)
		}
		key = "<sharedKey><keyType>" + kind + "</keyType><protected>false</protected><keyMaterial>" + escape(password) + "</keyMaterial></sharedKey>"
	}
	if auth == authSAE {
		// Many boxes offer WPA2 and WPA3 under one name.
		transition = `<transitionMode xmlns="http://www.microsoft.com/networking/WLAN/profile/v4">true</transitionMode>`
	}
	return `<?xml version="1.0"?>` +
		`<WLANProfile xmlns="http://www.microsoft.com/networking/WLAN/profile/v1">` +
		"<name>" + escape(name) + "</name>" +
		"<SSIDConfig><SSID><hex>" + strings.ToUpper(hex.EncodeToString(ssid)) + "</hex></SSID></SSIDConfig>" +
		"<connectionType>ESS</connectionType><connectionMode>auto</connectionMode>" +
		"<MSM><security><authEncryption><authentication>" + names[auth] + "</authentication><encryption>" + encryption + "</encryption><useOneX>false</useOneX>" + transition + "</authEncryption>" + key + "</security></MSM>" +
		"</WLANProfile>", nil
}

func escape(text string) string {
	var out strings.Builder
	_ = xml.EscapeText(&out, []byte(text)) // a Builder never fails
	return out.String()
}

// networkName is what an SSID reads like. It is any 32 bytes, UTF-8 most of the time.
func networkName(ssid []byte) string {
	if utf8.Valid(ssid) {
		return strings.ToValidUTF8(strings.Map(func(r rune) rune {
			if r < ' ' || r == 0x7f {
				return -1
			}
			return r
		}, string(ssid)), "")
	}
	latin := make([]rune, len(ssid))
	for i, b := range ssid {
		latin[i] = rune(b)
	}
	return string(latin)
}
