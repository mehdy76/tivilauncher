package stats

import (
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// addressAge is how long addresses are kept, which change seldom.
const addressAge = 5 * time.Second

// octets are the counters of a card since it started.
type octets struct{ received, sent uint64 }

// route returns the card that leads to the Internet, from the table of routes.
func (m machine) route() (card string) {
	best := ^uint64(0)
	for line := range strings.Lines(text(m.proc, "net/route")) {
		f := strings.Fields(line)
		if len(f) < 8 || f[1] != "00000000" || f[7] != "00000000" {
			continue
		}
		if metric, err := strconv.ParseUint(f[6], 10, 64); err == nil && metric < best {
			best, card = metric, f[0]
		}
	}
	return card
}

// addresses returns the first IPv4 address of each card that has one.
func addresses() map[string]string {
	cards, err := net.Interfaces()
	if err != nil {
		return nil
	}
	found := map[string]string{}
	for _, card := range cards {
		list, _ := card.Addrs()
		for _, a := range list {
			if on, ok := a.(*net.IPNet); ok && on.IP.To4() != nil {
				found[card.Name] = on.IP.String()
				break
			}
		}
	}
	return found
}

func exists(parts ...string) bool {
	_, err := os.Stat(filepath.Join(parts...))
	return err == nil
}

func entries(parts ...string) []string {
	found, _ := os.ReadDir(filepath.Join(parts...))
	names := make([]string, len(found))
	for i, e := range found {
		names[i] = e.Name()
	}
	return names
}

// listNetworks looks at every card, and compares its counters with those of the
// last sample. Virtual ones are only shown when they carry the connection.
func (s *sampler) listNetworks(elapsed time.Duration) []Network {
	best := s.route()
	if s.ips == nil || s.now().Sub(s.asked) > addressAge {
		s.ips, s.asked = s.addresses(), s.now()
	}
	var cards []card
	seen := map[string]octets{}
	for _, name := range entries(s.sys, "class/net") {
		dir := filepath.Join(s.sys, "class/net", name)
		kind := text(dir, "type")
		hardware := exists(dir, "device")
		leads := name == best
		if kind == "772" || !leads && (!hardware || kind != "1") { // 772: loopback
			continue
		}
		state := text(dir, "operstate")
		c := card{route: leads, Network: Network{
			ID: name, Name: name, Type: "other",
			// A tunnel does not know its state.
			Connected: state == "up" || state == "unknown" && text(dir, "carrier") == "1",
		}}
		switch {
		case exists(dir, "wireless") || exists(dir, "phy80211"):
			c.Type = "wifi"
		case kind == "1" && hardware:
			c.Type = "ethernet"
		}
		if hardware {
			c.Model = s.model(filepath.Join(dir, "device"))
		}
		received, ok1 := number(dir, "statistics/rx_bytes")
		sent, ok2 := number(dir, "statistics/tx_bytes")
		now := octets{received, sent}
		if ok1 && ok2 {
			seen[name] = now
		}
		if c.Connected {
			c.IP = s.ips[name]
			if speed, ok := number(dir, "speed"); ok && speed > 0 && speed < 1<<31 { // Mbit/s
				speed *= 1_000_000
				c.Link = &speed
			}
		}
		before, ok := s.octets[name]
		if ok && ok1 && ok2 && now.received >= before.received && now.sent >= before.sent && elapsed > 0 {
			down := float64(now.received-before.received) / elapsed.Seconds()
			up := float64(now.sent-before.sent) / elapsed.Seconds()
			c.Down, c.Up = &down, &up
		}
		cards = append(cards, c)
	}
	s.octets = seen
	return sortCards(cards)
}

// diskTimes are the counters of a disk since it started.
type diskTimes struct{ read, written, busy uint64 } // sectors, sectors, ms

// sector is that of the counters and sizes of /sys, whatever the disk has.
const sector = 512

// layers are block devices made of others, or of memory or files.
var layers = []string{"loop", "ram", "zram", "dm-", "md", "nbd", "sr", "fd"}

func isLayer(name string) bool {
	return slices.ContainsFunc(layers, func(prefix string) bool { return strings.HasPrefix(name, prefix) })
}

// disksOf returns the disks under a block device: itself, the one that holds the
// partition, or those of what an encrypted or logical volume is made of.
func (m machine) disksOf(device string, depth int) []string {
	if slaves := entries(m.sys, "class/block", device, "slaves"); len(slaves) > 0 && depth < 4 {
		var found []string
		for _, slave := range slaves {
			found = append(found, m.disksOf(slave, depth+1)...)
		}
		return found
	}
	if exists(m.sys, "block", device) {
		return []string{device}
	}
	for _, disk := range entries(m.sys, "block") {
		if exists(m.sys, "block", disk, device) {
			return []string{disk}
		}
	}
	return nil
}

// mounts returns the mount points of each disk, one for each volume. A volume
// spread over several disks counts for the first.
func (m machine) mounts() map[string][]string {
	points := map[string]string{} // the shortest of each device
	for line := range strings.Lines(text(m.proc, "self/mountinfo")) {
		before, after, ok := strings.Cut(line, " - ")
		f, source := strings.Fields(before), strings.Fields(after)
		if !ok || len(f) < 5 || len(source) < 2 || !strings.HasPrefix(source[1], "/dev/") {
			continue
		}
		// Spaces and the like are written in octal.
		point := unescape(f[4])
		// Those of the start of the PC and of packaged applications are not places for files.
		if point == "/boot" || strings.HasPrefix(point, "/boot/") || strings.HasPrefix(point, "/snap/") {
			continue
		}
		device := source[1]
		if resolved, err := filepath.EvalSymlinks(device); err == nil {
			device = resolved
		}
		device = base(device)
		if old, ok := points[device]; !ok || len(point) < len(old) {
			points[device] = point
		}
	}
	found := map[string][]string{}
	for device, point := range points {
		if disks := m.disksOf(device, 0); len(disks) > 0 {
			slices.Sort(disks)
			found[disks[0]] = append(found[disks[0]], point)
		}
	}
	for _, list := range found {
		slices.Sort(list)
	}
	return found
}

func unescape(s string) string {
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				out.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		out.WriteByte(s[i])
	}
	return out.String()
}

// listDisks looks at every disk.
func (s *sampler) listDisks(elapsed time.Duration) []Disk {
	mounted := s.mounts()
	seen := map[string]diskTimes{}
	var disks []disk
	for i, name := range entries(s.sys, "block") {
		if isLayer(name) {
			continue
		}
		dir := filepath.Join(s.sys, "block", name)
		sectors, _ := number(dir, "size")
		size := sectors * sector
		drives := append([]string{}, mounted[name]...)
		// A reader without a card, for instance.
		if len(drives) == 0 && size == 0 {
			continue
		}
		vendor := text(dir, "device/vendor")
		if vendor == "ATA" || strings.HasPrefix(vendor, "0x") {
			vendor = ""
		}
		model := text(dir, "device/model")
		if model == "" {
			model = text(dir, "device/name") // SD cards
		}
		model = strings.TrimSpace(vendor + " " + model)
		d := disk{number: i, virtual: !exists(dir, "device"), Disk: Disk{
			ID: name + " " + model + " " + strconv.FormatUint(size, 10), Model: model, Drives: drives,
		}}
		if size > 0 {
			d.Size = &size
		}
		if f := strings.Fields(text(dir, "stat")); len(f) >= 10 {
			count := func(at int) uint64 { n, _ := strconv.ParseUint(f[at], 10, 64); return n }
			now := diskTimes{count(2), count(6), count(9)}
			seen[name] = now
			before, ok := s.disks[name]
			if ok && elapsed > 0 && now.read >= before.read && now.written >= before.written && now.busy >= before.busy {
				read := float64(now.read-before.read) * sector / elapsed.Seconds()
				write := float64(now.written-before.written) * sector / elapsed.Seconds()
				active := percent(float64(now.busy-before.busy), float64(elapsed.Milliseconds()))
				d.Read, d.Write, d.Active = &read, &write, &active
			}
		}
		for _, point := range drives {
			free, total, ok := s.space(point)
			if !ok {
				continue
			}
			if d.Free == nil {
				d.Free, d.Total = new(uint64), new(uint64)
			}
			*d.Free += free
			*d.Total += total
		}
		disks = append(disks, d)
	}
	s.disks = seen
	return sortDisks(disks, "/")
}
