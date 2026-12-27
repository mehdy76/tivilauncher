package stats

import (
	"encoding/binary"
	"slices"
	"testing"
)

func TestShownCard(t *testing.T) {
	for _, c := range []struct {
		name           string
		kind           uint32
		flags          uint8
		present, route bool
		want           bool
	}{
		{"card of the PC", ifEthernet, flagHardware, true, false, true},
		{"removed card", ifEthernet, flagHardware, false, false, false},
		{"loopback", ifLoopback, flagHardware, true, false, false},
		{"filter on a card", ifWifi, flagHardware | flagFilter, true, false, false},
		{"virtual card", ifEthernet, 0, true, false, false},
		{"VPN that carries the connection", 53, 0, true, true, true},
	} {
		if got := shownCard(c.kind, c.flags, c.present, c.route); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestSortCards(t *testing.T) {
	named := func(name string, connected, route bool) card {
		return card{Network: Network{ID: name, Name: name, Connected: connected}, route: route}
	}
	var got []string
	for _, n := range sortCards([]card{named("Ethernet", false, false), named("Wi-Fi 2", true, false), named("Wi-Fi", true, true), named("Ethernet 2", true, false)}) {
		got = append(got, n.Name)
	}
	if want := []string{"Wi-Fi", "Ethernet 2", "Wi-Fi 2", "Ethernet"}; !slices.Equal(got, want) {
		t.Errorf("order = %q", got)
	}
}

func TestDiskNumber(t *testing.T) {
	for instance, want := range map[string]int{"12 D: E:": 12, "0": 0} {
		if number, ok := diskNumber(instance); !ok || number != want {
			t.Errorf("%q: %d %v", instance, number, ok)
		}
	}
	for _, name := range []string{"_Total", ""} {
		if _, ok := diskNumber(name); ok {
			t.Errorf("%q is a disk", name)
		}
	}
}

func TestSortDisks(t *testing.T) {
	of := func(number int, virtual bool, drives ...string) disk {
		return disk{number: number, virtual: virtual, Disk: Disk{Drives: drives}}
	}
	got := sortDisks([]disk{of(0, true, "V:"), of(2, false, "C:"), of(1, false, "D:"), of(3, false)}, "C:")
	var order []string
	for _, d := range got {
		if len(d.Drives) > 0 {
			order = append(order, d.Drives[0])
		} else {
			order = append(order, "-")
		}
	}
	if want := []string{"C:", "D:", "-", "V:"}; !slices.Equal(order, want) {
		t.Errorf("order = %q", order)
	}
}

func TestDescribeDisk(t *testing.T) {
	d := make([]byte, 64)
	binary.LittleEndian.PutUint32(d[16:], 40) // product, without vendor
	binary.LittleEndian.PutUint32(d[28:], busFileBackedVirtual)
	copy(d[40:], "Virtual Disk  \x00")
	if model, virtual := describeDisk(d); model != "Virtual Disk" || !virtual {
		t.Errorf("got %q %v", model, virtual)
	}
	binary.LittleEndian.PutUint32(d[12:], 1000) // outside: ignored
	if model, _ := describeDisk(d); model != "Virtual Disk" {
		t.Errorf("got %q", model)
	}
}
