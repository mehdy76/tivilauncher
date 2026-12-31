package cast

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// An iPhone that sends music listens to orders, with DACP, the protocol of the buttons of
// AirPlay speakers: it announces a port on the network, and takes orders over HTTP with
// the key that it gave when it connected.

var (
	errNoRemote = errors.New("the device cannot be controlled")
	errNotFound = errors.New("the device does not tell where to control it")
)

const (
	findTime  = 2 * time.Second
	orderTime = 3 * time.Second

	mdnsPort = 5353
	typeSRV  = 33
	classIN  = 1
)

// remoteKey is how to find a device, and what it wants to hear.
type remoteKey struct{ id, token string }

var (
	remoteID    = regexp.MustCompile(`^[0-9A-Fa-f]{1,16}$`)
	remoteToken = regexp.MustCompile(`^[0-9]{1,20}$`)
)

// readKey understands what UxPlay writes: both, each on a line.
func readKey(path string) (remoteKey, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return remoteKey{}, false
	}
	words := strings.Fields(string(data))
	if len(words) != 2 || !remoteID.MatchString(words[0]) || !remoteToken.MatchString(words[1]) {
		return remoteKey{}, false
	}
	return remoteKey{words[0], words[1]}, true
}

// remote sends orders, and remembers where the device was.
type remote struct {
	mu    sync.Mutex
	id    string
	place netip.AddrPort
}

var orders = &http.Client{
	Timeout:       orderTime,
	Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (r *remote) send(ctx context.Context, key remoteKey, command string) error {
	r.mu.Lock() // one order at a time, in their order
	defer r.mu.Unlock()
	if r.id == key.id {
		if err := order(ctx, r.place, key.token, command); err == nil {
			return nil
		}
		r.id = "" // the port may have changed
	}
	place, err := find(ctx, key.id)
	if err != nil {
		return err
	}
	if err := order(ctx, place, key.token, command); err != nil {
		return err
	}
	r.id, r.place = key.id, place
	return nil
}

func order(ctx context.Context, place netip.AddrPort, token, command string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+place.String()+"/ctrl-int/1/"+command, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Active-Remote", token)
	response, err := orders.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode/100 != 2 {
		return fmt.Errorf("the device refused: %s", response.Status)
	}
	return nil
}

// find asks every network for the device.
func find(ctx context.Context, id string) (netip.AddrPort, error) {
	return findFrom(ctx, id, homeAddresses(), &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: mdnsPort})
}

func findFrom(ctx context.Context, id string, addresses []net.IP, group *net.UDPAddr) (netip.AddrPort, error) {
	ctx, cancel := context.WithTimeout(ctx, findTime)
	defer cancel()
	found := make(chan netip.AddrPort, len(addresses))
	var asked sync.WaitGroup
	for _, address := range addresses {
		asked.Go(func() {
			if place, ok := ask(ctx, id, address, group); ok {
				found <- place
			}
		})
	}
	go func() { asked.Wait(); close(found) }()
	if place, ok := <-found; ok {
		return place, nil
	}
	return netip.AddrPort{}, errNotFound
}

func homeAddresses() (list []net.IP) {
	addresses, _ := net.InterfaceAddrs()
	for _, address := range addresses {
		if network, ok := address.(*net.IPNet); ok {
			if ip := network.IP.To4(); ip != nil && (ip.IsPrivate() || ip.IsLinkLocalUnicast()) {
				list = append(list, ip)
			}
		}
	}
	return list
}

// ask sends the question from one address, a few times as nothing tells that it was lost.
// The answer comes back to this socket only, for the question is not sent from port 5353.
func ask(ctx context.Context, id string, from net.IP, group *net.UDPAddr) (netip.AddrPort, bool) {
	socket, err := net.ListenUDP("udp4", &net.UDPAddr{IP: from})
	if err != nil {
		return netip.AddrPort{}, false
	}
	defer socket.Close()
	defer context.AfterFunc(ctx, func() { _ = socket.SetReadDeadline(time.Unix(1, 0)) })()
	var random [2]byte
	_, _ = rand.Read(random[:])
	number := binary.BigEndian.Uint16(random[:])
	names := remoteNames(id)
	question := remoteQuestion(number, names)
	go func() {
		for wait := 250 * time.Millisecond; ctx.Err() == nil; wait *= 2 {
			if _, err := socket.WriteToUDP(question, group); err != nil {
				return
			}
			select {
			case <-time.After(wait):
			case <-ctx.Done():
			}
		}
	}()
	buffer := make([]byte, 9000)
	for {
		n, sender, err := socket.ReadFromUDPAddrPort(buffer)
		if ctx.Err() != nil {
			return netip.AddrPort{}, false
		}
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return netip.AddrPort{}, false
			}
			continue // Windows also tells here that nobody listened
		}
		ip := sender.Addr().Unmap()
		if port, ok := remotePort(buffer[:n], number, names); ok && (ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLoopback()) {
			return netip.AddrPortFrom(ip, port), true
		}
	}
}

// remoteNames are those that the device may have on the network: with or without the
// zeros at the start of its id.
func remoteNames(id string) []string {
	const service = "._dacp._tcp.local"
	names := []string{"iTunes_Ctrl_" + id + service}
	if whole := strings.Repeat("0", 16-len(id)) + id; whole != id {
		names = append(names, "iTunes_Ctrl_"+whole+service)
	}
	return names
}

func remoteQuestion(number uint16, names []string) []byte {
	message := binary.BigEndian.AppendUint16(nil, number)
	message = append(message, 0, 0)
	message = binary.BigEndian.AppendUint16(message, uint16(len(names)))
	message = append(message, 0, 0, 0, 0, 0, 0)
	for _, name := range names {
		for label := range strings.SplitSeq(name, ".") {
			message = append(append(message, byte(len(label))), label...)
		}
		message = append(message, 0, 0, typeSRV, 0, classIN)
	}
	return message
}

// remotePort finds the port in an answer. The message comes from the network: nothing in
// it is trusted.
func remotePort(message []byte, number uint16, names []string) (uint16, bool) {
	const header, record = 12, 10
	if len(message) < header || binary.BigEndian.Uint16(message) != number || message[2]&0x80 == 0 {
		return 0, false
	}
	questions := int(binary.BigEndian.Uint16(message[4:]))
	records := int(binary.BigEndian.Uint16(message[6:])) + int(binary.BigEndian.Uint16(message[8:])) + int(binary.BigEndian.Uint16(message[10:]))
	at := header
	for range questions {
		_, next, ok := readName(message, at)
		if !ok {
			return 0, false
		}
		at = next + 4
	}
	for range records {
		name, next, ok := readName(message, at)
		if !ok || next+record > len(message) {
			return 0, false
		}
		kind, length := binary.BigEndian.Uint16(message[next:]), int(binary.BigEndian.Uint16(message[next+8:]))
		data := next + record
		if at = data + length; at > len(message) {
			return 0, false
		}
		if kind != typeSRV || length < 7 {
			continue
		}
		for _, wanted := range names {
			if strings.EqualFold(name, wanted) {
				port := binary.BigEndian.Uint16(message[data+4:])
				return port, port != 0
			}
		}
	}
	return 0, false
}

// readName reads a name, which may go on elsewhere in the message, and tells what follows.
func readName(message []byte, at int) (name string, next int, ok bool) {
	var labels []string
	next = -1
	for range 128 { // more would be a loop
		if at >= len(message) {
			return "", 0, false
		}
		length := int(message[at])
		switch {
		case length == 0:
			if next < 0 {
				next = at + 1
			}
			return strings.Join(labels, "."), next, true
		case length&0xc0 == 0xc0:
			if at+1 >= len(message) {
				return "", 0, false
			}
			if next < 0 {
				next = at + 2
			}
			at = (length&0x3f)<<8 | int(message[at+1])
		case length > 63 || at+1+length > len(message):
			return "", 0, false
		default:
			labels = append(labels, string(message[at+1:at+1+length]))
			at += 1 + length
		}
	}
	return "", 0, false
}
