package cast

import (
	"encoding/binary"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// answer is what an iPhone sends back: the name is that of the question, further up.
func answer(question []byte, name []byte, port uint16) []byte {
	message := append([]byte{question[0], question[1], 0x84, 0, question[4], question[5], 0, 1, 0, 0, 0, 0}, question[12:]...)
	message = append(append(message, name...), 0, typeSRV, 0x80, classIN, 0, 0, 0, 10, 0, 9, 0, 0, 0, 0)
	return append(binary.BigEndian.AppendUint16(message, port), 1, 'a', 0)
}

func TestFindAndOrder(t *testing.T) {
	var asked []string
	status := http.StatusNoContent
	phone := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path+" "+r.Header.Get("Active-Remote"))
		w.WriteHeader(status)
	}))
	defer phone.Close()
	place := netip.MustParseAddrPort(phone.Listener.Addr().String())
	mdns, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer mdns.Close()
	go func() {
		buffer := make([]byte, 1500)
		for first := true; ; first = false {
			n, from, err := mdns.ReadFromUDP(buffer)
			if err != nil {
				return
			}
			if !first { // the first one is lost
				_, _ = mdns.WriteToUDP([]byte("noise"), from)
				_, _ = mdns.WriteToUDP(answer(buffer[:n], []byte{0xc0, 12}, place.Port()), from)
			}
		}
	}()
	group := mdns.LocalAddr().(*net.UDPAddr)
	found, err := findFrom(t.Context(), "AB12", []net.IP{net.IPv4(127, 0, 0, 1)}, group)
	if err != nil || found != place {
		t.Fatalf("%v, %v", found, err)
	}

	r := &remote{id: "AB12", place: found}
	if err := r.send(t.Context(), remoteKey{"AB12", "42"}, "playpause"); err != nil {
		t.Error(err)
	}
	if len(asked) != 1 || asked[0] != "/ctrl-int/1/playpause 42" {
		t.Errorf("%q", asked)
	}
	status = http.StatusForbidden
	if order(t.Context(), found, "42", "nextitem") == nil {
		t.Error("the phone refused")
	}
}

func TestNobodyAnswers(t *testing.T) {
	quiet, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer quiet.Close()
	started := time.Now()
	if _, err := findFrom(t.Context(), "AB12", []net.IP{net.IPv4(127, 0, 0, 1)}, quiet.LocalAddr().(*net.UDPAddr)); err == nil {
		t.Error("found")
	}
	if took := time.Since(started); took > findTime+time.Second {
		t.Errorf("took %v", took)
	}
	if _, err := findFrom(t.Context(), "AB12", nil, nil); err == nil {
		t.Error("found without a network")
	}
}

func TestRemotePort(t *testing.T) {
	names := remoteNames("AB12")
	if len(names) != 2 || names[1] != "iTunes_Ctrl_000000000000AB12._dacp._tcp.local" {
		t.Errorf("%q", names)
	}
	question := remoteQuestion(7, names)
	good := answer(question, []byte{0xc0, 12}, 3689)
	if port, ok := remotePort(good, 7, names); !ok || port != 3689 {
		t.Errorf("%d, %v", port, ok)
	}
	for name, message := range map[string][]byte{
		"question": question, "loop": answer(question, []byte{0xc0, byte(len(question))}, 3689),
		"other name": answer(question, []byte{1, 'x', 0}, 3689), "no port": answer(question, []byte{0xc0, 12}, 0),
	} {
		if port, ok := remotePort(message, 7, names); ok {
			t.Errorf("%s: %d", name, port)
		}
	}
	if _, ok := remotePort(good, 8, names); ok {
		t.Error("the answer to another question")
	}
	for i := range good { // cut or broken, it must not fail
		remotePort(good[:i], 7, names)
		for _, b := range []byte{0, 0x3f, 0xc0, 0xff} {
			broken := append([]byte(nil), good...)
			broken[i] = b
			remotePort(broken, 7, names)
		}
	}
}

func TestReadKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "key")
	for text, want := range map[string]bool{
		"5B1907B7D13596A0\r\n953494561\r\n": true, "": false, "5B19\n": false, "(null)\n1\n": false, "5B19\n1 2\n": false, "5B1907B7D13596A00\n1\n": false,
	} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if key, ok := readKey(path); ok != want {
			t.Errorf("%q: %+v, %v", text, key, ok)
		}
	}
}
