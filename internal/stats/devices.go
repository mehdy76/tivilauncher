package stats

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
)

// Kinds of interface, from ipifcons.h.
const (
	ifEthernet = 6
	ifLoopback = 24
	ifTunnel   = 131
	ifWifi     = 71
)

// Flags of MIB_IF_ROW2.
const (
	flagHardware = 1 << 0
	flagFilter   = 1 << 1
)

// shownCard tells which interfaces of Windows are worth showing: the cards of the
// PC that are there, and the virtual one that carries the connection (a VPN, the
// switch of Hyper-V). Windows also lists filters, tunnels and many others.
func shownCard(kind uint32, flags uint8, present, route bool) bool {
	if flags&flagFilter != 0 || kind == ifLoopback {
		return false
	}
	return route || (present && flags&flagHardware != 0 && kind != ifTunnel)
}

// card is a network with what orders it.
type card struct {
	Network
	route bool
}

// sortCards puts the card of the connection first, the unplugged ones last.
func sortCards(cards []card) []Network {
	rank := func(c card) int {
		switch {
		case c.route:
			return 0
		case c.Connected:
			return 1
		}
		return 2
	}
	slices.SortFunc(cards, func(a, b card) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), strings.Compare(a.Name, b.Name), strings.Compare(a.ID, b.ID))
	})
	out := make([]Network, len(cards))
	for i, c := range cards {
		out[i] = c.Network
	}
	return out
}

// diskNumber reads the name of an instance of the PhysicalDisk counters, such as
// "0 C: D:". The letters after the number are not used: Windows leaves some out.
func diskNumber(instance string) (int, bool) {
	first, _, _ := strings.Cut(instance, " ")
	number, err := strconv.Atoi(first)
	return number, err == nil // not "_Total"
}

// disk is a Disk with what orders it.
type disk struct {
	Disk
	number  int
	virtual bool // a file that Windows shows as a disk
}

// sortDisks puts the disk of Windows first, the virtual ones last.
func sortDisks(disks []disk, system string) []Disk {
	rank := func(d disk) int {
		switch {
		case slices.Contains(d.Drives, system):
			return 0
		case d.virtual:
			return 2
		}
		return 1
	}
	slices.SortFunc(disks, func(a, b disk) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(a.number, b.number))
	})
	out := make([]Disk, len(disks))
	for i, d := range disks {
		out[i] = d.Disk
	}
	return out
}
