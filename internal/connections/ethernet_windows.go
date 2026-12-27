package connections

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Values of ipifcons.h, ntddndis.h and netioapi.h.
const (
	typeEthernet    = 6
	mediumBluetooth = 10
	mediaConnected  = 1
	notPresent      = 6
	flagHardware    = 1 << 0
	flagFilter      = 1 << 1
)

var procFreeMibTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("FreeMibTable")

// ethernetCards lists the real ones: neither a VPN, nor a virtual machine, nor a phone.
// Windows does not list one that is turned off, which takes an administrator to change.
func ethernetCards() ([]Card, error) {
	var table *windows.MibIfTable2
	if err := windows.GetIfTable2Ex(windows.MibIfTableNormal, &table); err != nil {
		return nil, err
	}
	defer func() { _, _, _ = procFreeMibTable.Call(uintptr(unsafe.Pointer(table))) }()
	var cards []Card
	for _, row := range unsafe.Slice(&table.Table[0], table.NumEntries) {
		if !isWired(&row) {
			continue
		}
		card := Card{Name: windows.UTF16ToString(row.Alias[:]), Plugged: row.MediaConnectState == mediaConnected}
		if card.Plugged {
			card.Speed, card.Address = row.TransmitLinkSpeed, addressOf(row.InterfaceGuid)
		}
		cards = append(cards, card)
	}
	return cards, nil
}

func isWired(row *windows.MibIfRow2) bool {
	return row.Type == typeEthernet && row.InterfaceAndOperStatusFlags&flagHardware != 0 &&
		row.InterfaceAndOperStatusFlags&flagFilter == 0 && row.PhysicalMediumType != mediumBluetooth &&
		row.OperStatus != notPresent // taken out of the PC, but Windows remembers it
}

// addressOf returns the IPv4 address of a card, or "".
func addressOf(guid windows.GUID) string {
	size := uint32(16 << 10)
	for range 3 {
		buffer := make([]uint64, size/8+1) // aligned
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buffer[0]))
		const skip = windows.GAA_FLAG_SKIP_ANYCAST | windows.GAA_FLAG_SKIP_MULTICAST | windows.GAA_FLAG_SKIP_DNS_SERVER
		err := windows.GetAdaptersAddresses(windows.AF_INET, skip, 0, first, &size)
		if errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) {
			continue
		}
		if err != nil {
			return ""
		}
		for card := first; card != nil; card = card.Next {
			if windows.BytePtrToString(card.AdapterName) != guid.String() {
				continue
			}
			for a := card.FirstUnicastAddress; a != nil; a = a.Next {
				if ip := a.Address.IP(); ip != nil {
					return ip.String()
				}
			}
		}
		return ""
	}
	return ""
}
