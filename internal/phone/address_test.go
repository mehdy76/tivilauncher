package phone

import (
	"net"
	"testing"
)

func TestAddressFor(t *testing.T) {
	const wifi, cable, vpn = 1, 2, 3
	cards := map[int][]net.Addr{}
	for card, addresses := range map[int][]string{
		wifi:  {"fe80::1/64", "169.254.1.1/16", "192.168.1.174/24"},
		cable: {"192.168.1.20/24"},
		vpn:   {"10.5.0.2/16"},
		4:     {"203.0.113.5/24"},
	} {
		for _, address := range addresses {
			ip, network, err := net.ParseCIDR(address)
			if err != nil {
				t.Fatal(err)
			}
			cards[card] = append(cards[card], &net.IPNet{IP: ip, Mask: network.Mask})
		}
	}
	route := func(gateway string, card int, metric uint32) defaultRoute {
		return defaultRoute{net.ParseIP(gateway), card, metric}
	}
	home := route("192.168.1.254", wifi, 50)
	for name, c := range map[string]struct {
		routes []defaultRoute
		want   string
	}{
		"no network":      {nil, ""},
		"one route":       {[]defaultRoute{home}, "192.168.1.174"},
		"lowest metric":   {[]defaultRoute{home, route("192.168.1.254", cable, 25)}, "192.168.1.20"},
		"VPN in front":    {[]defaultRoute{route("0.0.0.0", vpn, 5), home}, "192.168.1.174"},
		"on the Internet": {[]defaultRoute{route("203.0.113.1", 4, 5)}, ""},
		"card is gone":    {[]defaultRoute{route("192.168.1.254", 9, 5)}, ""},
	} {
		if got := addressFor(c.routes, func(card int) []net.Addr { return cards[card] }); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestUse(t *testing.T) {
	const usual = "192.168.1.174"
	for name, c := range map[string]struct{ card, usual, want string }{
		"no choice":        {"", usual, usual},
		"another card":     {"Ethernet", usual, "10.0.0.2"},
		"card is gone":     {"VPN", usual, usual},
		"no default route": {"", "", ""},
		"chosen, no route": {"Ethernet", "", "10.0.0.2"},
	} {
		found := []Address{{Card: "Wi-Fi", IP: usual}, {Card: "Ethernet", IP: "10.0.0.2"}}
		if got := use(found, c.card, c.usual); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
		for _, address := range found {
			if address.Used != (address.IP == c.want) {
				t.Errorf("%s: shown as %+v", name, found)
			}
		}
	}
}

func TestChoose(t *testing.T) {
	s := testService(t, &fakeHost{})
	s.usual = "192.168.1.174"
	s.addresses = []Address{{Card: "Wi-Fi", IP: s.usual}, {Card: "Ethernet", IP: "10.0.0.2"}}
	for card, want := range map[string]string{"Ethernet": "Ethernet", "Wi-Fi": ""} {
		if got, err := s.Choose(card); err != nil || got != want {
			t.Errorf("%s: %q, %v", card, got, err)
		}
	}
	if _, err := s.Choose("x"); err == nil {
		t.Error("accepted an unknown card")
	}
}

func TestDefaultRoutesOfThisPC(t *testing.T) {
	routes, err := defaultRoutes()
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range routes {
		t.Logf("%+v", route)
	}
	t.Logf("address: %q of %+v", usualAddress(), addresses())
}
