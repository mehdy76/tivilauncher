package stats

import (
	"encoding/binary"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// octets are the counters of a card since it started.
type octets struct{ received, sent uint64 }

// route returns the number of the card that leads to the Internet. Looking in the
// table of routes sends nothing.
func route() (index uint32, ok bool) {
	err := windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: [4]byte{1, 1, 1, 1}}, &index)
	return index, err == nil
}

// listNetworks looks at every card, and compares its counters with those of the
// last sample.
func (s *sampler) listNetworks(elapsed time.Duration) []Network {
	var table *windows.MibIfTable2
	if err := windows.GetIfTable2Ex(windows.MibIfEntryNormal, &table); err != nil {
		return nil
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	best, routed := route()
	// Listing the addresses costs more than all the rest of the network.
	if time.Since(s.asked) > addressAge {
		s.ips, s.asked = addresses(), time.Now()
	}
	var cards []card
	seen := map[uint64]octets{}
	rows := unsafe.Slice(&table.Table[0], table.NumEntries)
	for i := range rows {
		row := &rows[i]
		leads := routed && row.InterfaceIndex == best
		if !shownCard(row.Type, row.InterfaceAndOperStatusFlags, row.OperStatus != windows.IfOperStatusNotPresent, leads) {
			continue
		}
		c := card{route: leads, Network: Network{
			ID:        strconv.FormatUint(row.InterfaceLuid, 16),
			Name:      windows.UTF16ToString(row.Alias[:]),
			Model:     windows.UTF16ToString(row.Description[:]),
			Type:      "other",
			Connected: row.OperStatus == windows.IfOperStatusUp,
		}}
		switch row.Type {
		case ifWifi:
			c.Type = "wifi"
		case ifEthernet:
			c.Type = "ethernet"
		}
		now := octets{row.InOctets, row.OutOctets}
		seen[row.InterfaceLuid] = now
		if c.Connected {
			c.IP = s.ips[row.InterfaceIndex]
			// Some virtual cards give all the bits set, or nothing.
			if speed := row.ReceiveLinkSpeed; speed > 0 && speed < 1<<62 {
				c.Link = &speed
			}
		}
		before, ok := s.octets[row.InterfaceLuid]
		if ok && now.received >= before.received && now.sent >= before.sent && elapsed > 0 {
			down := float64(now.received-before.received) / elapsed.Seconds()
			up := float64(now.sent-before.sent) / elapsed.Seconds()
			c.Down, c.Up = &down, &up
		}
		cards = append(cards, c)
	}
	s.octets = seen
	return sortCards(cards)
}

// diskCounters are those of every disk. queue needs no second sample: it says
// which disks there are from the first one.
type diskCounters struct{ queue, read, write, idle uintptr }

func addDiskCounters(q query) diskCounters {
	const disks = `\PhysicalDisk(*)\`
	return diskCounters{
		queue: q.add(disks + `Current Disk Queue Length`),
		read:  q.add(disks + `Disk Read Bytes/sec`),
		write: q.add(disks + `Disk Write Bytes/sec`),
		idle:  q.add(disks + `% Idle Time`),
	}
}

// listDisks looks at every disk. Those that come and go are followed by the
// counters themselves.
func (s *sampler) listDisks() []Disk {
	of := func(counter uintptr) map[string]float64 {
		found := map[string]float64{}
		_ = values(counter, &s.items, func(instance string, value float64) { found[instance] = value })
		return found
	}
	present, read, write, idle := of(s.disks.queue), of(s.disks.read), of(s.disks.write), of(s.disks.idle)
	infos := make(map[int]diskInfo, len(present))
	if time.Since(s.drivesAsked) > addressAge {
		s.drives, s.drivesAsked = driveLetters(), time.Now()
	}
	var disks []disk
	for instance := range present {
		number, ok := diskNumber(instance)
		if !ok {
			continue
		}
		info, known := s.diskInfos[number]
		if !known || info.instance != instance || time.Since(info.asked) > addressAge {
			info = readDisk(number)
			info.instance, info.asked = instance, time.Now()
		}
		infos[number] = info
		drives := append([]string{}, s.drives[number]...)
		// A reader without a card, for instance.
		if len(drives) == 0 && info.size == 0 {
			continue
		}
		d := disk{number: number, virtual: info.virtual, Disk: Disk{
			ID:    strconv.Itoa(number) + " " + info.model + " " + strconv.FormatUint(info.size, 10),
			Model: info.model, Drives: drives,
		}}
		if info.size > 0 {
			d.Size = &info.size
		}
		if v, ok := read[instance]; ok {
			d.Read = &v
		}
		if v, ok := write[instance]; ok {
			d.Write = &v
		}
		if v, ok := idle[instance]; ok {
			active := percent(100-v, 100)
			d.Active = &active
		}
		for _, drive := range drives {
			free, total := space(drive)
			if free == nil {
				continue
			}
			if d.Free == nil {
				d.Free, d.Total = new(uint64), new(uint64)
			}
			*d.Free += *free
			*d.Total += *total
		}
		disks = append(disks, d)
	}
	s.diskInfos = infos
	return sortDisks(disks, s.drive)
}

// driveLetters returns the letters of the volumes of each disk. Network drives
// are not looked at. A volume spread over several disks counts for the first.
func driveLetters() map[int][]string {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	found := map[int][]string{}
	for i := range 26 {
		if mask&(1<<i) == 0 {
			continue
		}
		letter := string(rune('A'+i)) + ":"
		root, err := windows.UTF16PtrFromString(letter + `\`)
		if err != nil {
			continue
		}
		if kind := windows.GetDriveType(root); kind != windows.DRIVE_FIXED && kind != windows.DRIVE_REMOVABLE {
			continue
		}
		if number, ok := volumeDisk(letter); ok {
			found[number] = append(found[number], letter)
		}
	}
	return found
}

// volumeDisk returns the number of the disk of a volume. It fails for a drive
// without a medium.
func volumeDisk(letter string) (int, bool) {
	handle, ok := openDevice(`\\.\` + letter)
	if !ok {
		return 0, false
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	// VOLUME_DISK_EXTENTS: a count, then extents of 24 bytes starting at 8, each
	// with the number of its disk first. Room for several.
	var out [256]byte
	var got uint32
	err := windows.DeviceIoControl(handle, ioctlVolumeDiskExtents, nil, 0, &out[0], uint32(len(out)), &got, nil)
	if err != nil || got < 12 {
		return 0, false
	}
	return int(binary.LittleEndian.Uint32(out[8:])), true
}

// openDevice opens a disk or a volume for no access, which needs no right and
// reads nothing from it.
func openDevice(path string) (windows.Handle, bool) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, false
	}
	handle, err := windows.CreateFile(name, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	return handle, err == nil
}

// diskInfo is what a disk says of itself.
type diskInfo struct {
	model    string
	size     uint64
	virtual  bool
	instance string // of the counters, when asked
	asked    time.Time
}

const (
	ioctlStorageQueryProperty = 0x002D1400
	ioctlDiskGeometryEx       = 0x000700A0
	ioctlVolumeDiskExtents    = 0x00560000
	// Of STORAGE_BUS_TYPE.
	busVirtual           = 14
	busFileBackedVirtual = 15
)

// readDisk asks a disk for its model and size.
func readDisk(number int) (info diskInfo) {
	handle, ok := openDevice(`\\.\PhysicalDrive` + strconv.Itoa(number))
	if !ok {
		return info
	}
	defer func() { _ = windows.CloseHandle(handle) }()

	var got uint32
	// STORAGE_PROPERTY_QUERY: the device property, standard query.
	var property [12]byte
	out := make([]byte, 1024)
	if windows.DeviceIoControl(handle, ioctlStorageQueryProperty, &property[0], uint32(len(property)), &out[0], uint32(len(out)), &got, nil) == nil && got >= 32 {
		info.model, info.virtual = describeDisk(out[:got])
	}
	// DISK_GEOMETRY_EX: the size follows a DISK_GEOMETRY of 24 bytes.
	if windows.DeviceIoControl(handle, ioctlDiskGeometryEx, nil, 0, &out[0], uint32(len(out)), &got, nil) == nil && got >= 32 {
		info.size = binary.LittleEndian.Uint64(out[24:])
	}
	return info
}

// describeDisk reads a STORAGE_DEVICE_DESCRIPTOR: the offsets of its texts are
// counted from its start, 0 for none.
func describeDisk(d []byte) (model string, virtual bool) {
	text := func(at int) string {
		offset := int(binary.LittleEndian.Uint32(d[at:]))
		if offset == 0 || offset >= len(d) {
			return ""
		}
		end := offset
		for end < len(d) && d[end] != 0 {
			end++
		}
		return strings.TrimSpace(string(d[offset:end]))
	}
	bus := binary.LittleEndian.Uint32(d[28:])
	return strings.TrimSpace(text(12) + " " + text(16)), bus == busVirtual || bus == busFileBackedVirtual
}
