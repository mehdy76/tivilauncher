package phone

import (
	"encoding/binary"
	"net"
	"os"
	"strconv"
	"strings"
)

var routeTable = "/proc/net/route"

// defaultRoutes reads the routes of the kernel to 0.0.0.0/0.
func defaultRoutes() ([]defaultRoute, error) {
	data, err := os.ReadFile(routeTable)
	if err != nil {
		return nil, err
	}
	return parseRoutes(string(data), func(name string) (int, bool) {
		card, err := net.InterfaceByName(name)
		if err != nil || card.Flags&net.FlagUp == 0 {
			return 0, false
		}
		return card.Index, true
	}), nil
}

// parseRoutes reads /proc/net/route: the card, the destination, the gateway, the
// flags, two counters, the metric and the mask.
func parseRoutes(table string, index func(name string) (int, bool)) []defaultRoute {
	const up = 1 // RTF_UP
	var routes []defaultRoute
	for line := range strings.Lines(table) {
		f := strings.Fields(line)
		if len(f) < 8 || f[1] != "00000000" || f[7] != "00000000" {
			continue
		}
		next, err1 := strconv.ParseUint(f[2], 16, 32)
		flags, err2 := strconv.ParseUint(f[3], 16, 32)
		metric, err3 := strconv.ParseUint(f[6], 10, 32)
		card, ok := index(f[0])
		if err1 != nil || err2 != nil || err3 != nil || flags&up == 0 || !ok {
			continue
		}
		gateway := make(net.IP, net.IPv4len)
		binary.NativeEndian.PutUint32(gateway, uint32(next)) // as it is in memory
		routes = append(routes, defaultRoute{gateway, card, uint32(metric)})
	}
	return routes
}
