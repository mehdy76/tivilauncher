package phone

import (
	"cmp"
	"encoding/binary"
	"net"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

// defaultRoute is a way out of the local network.
type defaultRoute struct {
	gateway net.IP
	card    int    // index of the network card
	metric  uint32 // the lowest wins
}

// Address is one of those that this PC has on local networks.
type Address struct {
	Card string `json:"card"` // name of the network card, as Windows shows it
	IP   string `json:"ip"`
	Used bool   `json:"used"` // the one phones connect to
}

// addresses lists one address for each network card.
func addresses() []Address {
	cards, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var found []Address
	for _, card := range cards {
		if card.Flags&net.FlagUp == 0 || card.Flags&net.FlagLoopback != 0 {
			continue
		}
		list, _ := card.Addrs()
		for _, address := range list {
			if on, ok := address.(*net.IPNet); ok && on.IP.To4() != nil && on.IP.IsPrivate() {
				found = append(found, Address{Card: card.Name, IP: on.IP.String()})
				break
			}
		}
	}
	return found
}

// use marks the address of the card that the user chose, or else the usual one,
// and returns it. The card may be gone: a cable, a VPN.
func use(found []Address, card, usual string) string {
	chosen := slices.IndexFunc(found, func(a Address) bool { return a.Card == card })
	if chosen < 0 {
		chosen = slices.IndexFunc(found, func(a Address) bool { return a.IP == usual })
	}
	if chosen < 0 {
		return usual
	}
	found[chosen].Used = true
	return found[chosen].IP
}

// Addresses lists one address for each network card, that of the home network marked as
// used and first.
func Addresses() []Address {
	found := addresses()
	use(found, "", usualAddress())
	slices.SortStableFunc(found, func(a, b Address) int {
		switch {
		case a.Used == b.Used:
			return 0
		case a.Used:
			return -1
		}
		return 1
	})
	return found
}

// usualAddress is the address of this PC on the network of its default route,
// empty without one.
func usualAddress() string {
	routes, err := defaultRoutes()
	if err != nil {
		return ""
	}
	return addressFor(routes, func(card int) []net.Addr {
		found, err := net.InterfaceByIndex(card)
		if err != nil {
			return nil
		}
		addresses, _ := found.Addrs()
		return addresses
	})
}

// addressFor looks for the address next to the gateway. A VPN often adds a
// default route of its own, but without a gateway on a network that a phone
// could be on: the next route is then the one of the home.
func addressFor(routes []defaultRoute, addresses func(card int) []net.Addr) string {
	routes = slices.SortedStableFunc(slices.Values(routes), func(a, b defaultRoute) int { return cmp.Compare(a.metric, b.metric) })
	for _, route := range routes {
		for _, address := range addresses(route.card) {
			// Private: never on the Internet itself.
			if on, ok := address.(*net.IPNet); ok && on.IP.To4() != nil && on.IP.IsPrivate() && on.Contains(route.gateway) {
				return on.IP.String()
			}
		}
	}
	return ""
}

// defaultRoutes reads the routes of Windows to 0.0.0.0/0.
func defaultRoutes() ([]defaultRoute, error) {
	var table *windows.MibIpForwardTable2
	if err := windows.GetIpForwardTable2(windows.AF_INET, &table); err != nil {
		return nil, err
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	var routes []defaultRoute
	for _, row := range table.Rows() {
		if row.DestinationPrefix.PrefixLength != 0 {
			continue
		}
		// Windows adds the metric of the card to the one of the route.
		card := windows.MibIpInterfaceRow{Family: windows.AF_INET, InterfaceIndex: row.InterfaceIndex}
		if err := windows.GetIpInterfaceEntry(&card); err != nil || card.Connected == 0 {
			continue
		}
		gateway := make(net.IP, net.IPv4len)
		binary.LittleEndian.PutUint32(gateway, row.NextHop.Data[0]) // as it is in memory
		routes = append(routes, defaultRoute{gateway, int(row.InterfaceIndex), row.Metric + card.Metric})
	}
	return routes, nil
}
