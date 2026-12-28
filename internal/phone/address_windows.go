package phone

import (
	"encoding/binary"
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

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
