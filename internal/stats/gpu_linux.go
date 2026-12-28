package stats

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// PCI vendors.
const (
	vendorAMD    = "1002"
	vendorIntel  = "8086"
	vendorNVIDIA = "10de"
)

var vendors = map[string]string{vendorAMD: "AMD", vendorIntel: "Intel", vendorNVIDIA: "NVIDIA"}

// graphics is one card.
type graphics struct {
	address string // on the PCI bus
	device  string // folder of /sys
	vendor  string
	name    string
}

func (m machine) graphicsCards() []graphics {
	var found []graphics
	for _, name := range entries(m.sys, "class/drm") {
		// The others are the outputs, such as card0-HDMI-A-1.
		if n, ok := strings.CutPrefix(name, "card"); !ok || strings.Trim(n, "0123456789") != "" {
			continue
		}
		device := filepath.Join(m.sys, "class/drm", name, "device")
		vendor := strings.TrimPrefix(text(device, "vendor"), "0x")
		if vendor == "" {
			continue // not on a bus: of a virtual machine or of WSL
		}
		address := name
		for line := range strings.Lines(text(device, "uevent")) {
			if slot, ok := strings.CutPrefix(strings.TrimSpace(line), "PCI_SLOT_NAME="); ok {
				address = slot
			}
		}
		found = append(found, graphics{address: address, device: device, vendor: vendor, name: m.model(device)})
	}
	return found
}

// model names a PCI device from the list of the system.
func (m machine) model(device string) string {
	vendor := strings.TrimPrefix(text(device, "vendor"), "0x")
	id := strings.TrimPrefix(text(device, "device"), "0x")
	if vendor == "" {
		return ""
	}
	maker, name := pciName(m.pciIDs, vendor, id)
	if short, ok := vendors[vendor]; ok {
		maker = short
	}
	// The name that is sold is between brackets, after that of the chip.
	if _, after, ok := strings.Cut(name, "["); ok {
		name, _, _ = strings.Cut(after, "]")
	}
	return strings.TrimSpace(maker + " " + name)
}

func pciName(path, vendor, device string) (maker, name string) {
	file, err := os.Open(path)
	if err != nil {
		return "", ""
	}
	defer func() { _ = file.Close() }()
	lines := bufio.NewScanner(file)
	for lines.Scan() {
		line := lines.Text()
		switch {
		case line == "" || line[0] == '#':
		case line[0] != '\t':
			if maker != "" {
				return maker, ""
			}
			if rest, ok := strings.CutPrefix(line, vendor+"  "); ok {
				maker = rest
			}
		case maker != "":
			if rest, ok := strings.CutPrefix(line, "\t"+device+"  "); ok {
				return maker, rest
			}
		}
	}
	return maker, ""
}

// engineKey is one engine of one client of a card. A process may hold the same
// client through several files.
type engineKey struct{ card, client, engine string }

// use is what a client has taken of an engine since it started.
type use struct {
	process uint32
	ns      uint64
}

// clients reads what the drivers say of each process, in the files that it holds
// open. Only those of the user are readable.
func (m machine) clients(list []process) map[engineKey]use {
	found := map[engineKey]use{}
	for _, p := range list {
		dir := filepath.Join(m.proc, strconv.FormatUint(uint64(p.id), 10))
		for _, fd := range entries(dir, "fd") {
			// Cheaper than reading the information of every file.
			target, err := os.Readlink(filepath.Join(dir, "fd", fd))
			if err != nil || !strings.HasPrefix(target, "/dev/dri/") {
				continue
			}
			info := values(text(dir, "fdinfo", fd))
			client, card := info["drm-client-id"], info["drm-pdev"]
			if client == "" {
				continue
			}
			for name, value := range info {
				engine, ok := strings.CutPrefix(name, "drm-engine-")
				ns, err := strconv.ParseUint(strings.TrimSuffix(value, " ns"), 10, 64)
				if ok && err == nil && !strings.HasPrefix(engine, "capacity-") {
					found[engineKey{card, client, engine}] = use{p.id, ns}
				}
			}
		}
	}
	return found
}

// gpu tells of the card that works the most, and how busy each process keeps one.
func (s *sampler) gpu(list []process, elapsed time.Duration) (*GPU, gpuLoads) {
	loads := newGPULoads()
	if len(s.cards) == 0 {
		return nil, loads
	}
	now := s.clients(list)
	measured := map[string]bool{} // cards
	if elapsed > 0 {
		engines := map[string]float64{} // of every process together
		for key, u := range now {
			before, ok := s.engines[key]
			if !ok || u.ns < before {
				continue
			}
			share := percent(float64(u.ns-before), float64(elapsed.Nanoseconds()))
			name := key.card + " " + key.engine
			engines[name] += share
			loads.adapters[key.card] = min(100, max(loads.adapters[key.card], engines[name]))
			measured[key.card] = true
			loads.processes[u.process] = min(100, max(loads.processes[u.process], share))
		}
	}
	s.engines = map[engineKey]uint64{}
	for key, u := range now {
		s.engines[key] = u.ns
	}

	ids := make([]string, len(s.cards))
	found := make([]GPU, len(s.cards))
	for i, c := range s.cards {
		ids[i] = c.address
		g := GPU{Name: c.name}
		if measured[c.address] {
			load := loads.adapters[c.address]
			g.Load = &load
		}
		switch c.vendor {
		case vendorAMD:
			if busy, ok := number(c.device, "gpu_busy_percent"); ok {
				load := min(100, float64(busy))
				g.Load, loads.adapters[c.address] = &load, load
			}
			g.Dedicated, g.DedicatedTotal = optional(c.device, "mem_info_vram_used"), optional(c.device, "mem_info_vram_total")
			g.Shared, g.SharedTotal = optional(c.device, "mem_info_gtt_used"), optional(c.device, "mem_info_gtt_total")
		case vendorNVIDIA:
			if s.nvml != nil {
				s.nvml.read(c.address, &g)
				if g.Load != nil {
					loads.adapters[c.address] = *g.Load
				}
			}
		}
		found[i] = g
	}
	return &found[loads.busiest(ids)], loads
}
