package connections

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ethernetCards lists the real ones: neither a VPN, nor a virtual machine, nor a
// phone on Bluetooth. The kernel tells, with or without NetworkManager.
func ethernetCards() ([]Card, error) {
	return cardsIn("/sys/class/net", func(name string) string {
		card, err := net.InterfaceByName(name)
		if err != nil {
			return ""
		}
		list, _ := card.Addrs()
		for _, a := range list {
			if on, ok := a.(*net.IPNet); ok && on.IP.To4() != nil {
				return on.IP.String()
			}
		}
		return ""
	})
}

func cardsIn(folder string, address func(name string) string) ([]Card, error) {
	found, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	var cards []Card
	for _, entry := range found {
		dir := filepath.Join(folder, entry.Name())
		read := func(name string) string {
			data, _ := os.ReadFile(filepath.Join(dir, name))
			return strings.TrimSpace(string(data))
		}
		has := func(name string) bool {
			_, err := os.Stat(filepath.Join(dir, name))
			return err == nil
		}
		// 1 is Ethernet, which Wi-Fi cards say too. Virtual ones have no device.
		if read("type") != "1" || !has("device") || has("wireless") || has("phy80211") {
			continue
		}
		card := Card{Name: entry.Name(), Plugged: read("carrier") == "1"}
		if card.Plugged {
			if speed, err := strconv.ParseUint(read("speed"), 10, 32); err == nil { // Mbit/s, -1 when unknown
				card.Speed = speed * 1_000_000
			}
			card.Address = address(entry.Name())
		}
		cards = append(cards, card)
	}
	return cards, nil
}
