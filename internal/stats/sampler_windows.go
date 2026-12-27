package stats

import (
	"cmp"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// filetimeEpoch is 1970 in the 100 ns that Windows counts since 1601.
const filetimeEpoch = 116444736000000000

const addressAge = 5 * time.Second

// sampler holds what two samples are compared with. One is made when somebody
// starts looking, and dropped afterwards.
type sampler struct {
	query              query
	frequency, speed   uintptr
	engines, dedicated uintptr
	shared             uintptr
	read, write, idle  uintptr
	items              []pdhItem
	processBuffer      []byte
	cards              []adapter
	host, cpu, drive   string
	physical           int
	judge              judge
	at                 time.Time
	processors         []processorTimes
	busy               map[processKey]int64
	known              map[processKey]seen
	names              map[string]string // by file
	card               uint32            // of the network
	ip                 string            // its address, asked now and then
	asked              time.Time         // when
	received, sent     uint64
}

// processKey tells a process from a later one with the same number.
type processKey struct {
	id      uint32
	created int64
}

func newSampler() *sampler {
	s := &sampler{
		cards: adapters(), cpu: strings.TrimSpace(processorName()), physical: physicalCores(), judge: newJudge(),
		busy: map[processKey]int64{}, known: map[processKey]seen{}, names: map[string]string{}, drive: "C:",
	}
	s.host, _ = os.Hostname()
	if dir, err := windows.GetSystemWindowsDirectory(); err == nil && len(dir) > 1 {
		s.drive = dir[:2]
	}
	q, err := openQuery()
	if err != nil {
		return s // what comes from the counters stays absent
	}
	s.query = q
	s.frequency = q.add(`\Processor Information(_Total)\Processor Frequency`)
	s.speed = q.add(`\Processor Information(_Total)\% Processor Performance`)
	s.engines = q.add(`\GPU Engine(*)\Utilization Percentage`)
	s.dedicated = q.add(`\GPU Adapter Memory(*)\Dedicated Usage`)
	s.shared = q.add(`\GPU Adapter Memory(*)\Shared Usage`)
	disk := `\LogicalDisk(` + s.drive + `)\`
	s.read = q.add(disk + `Disk Read Bytes/sec`)
	s.write = q.add(disk + `Disk Write Bytes/sec`)
	s.idle = q.add(disk + `% Idle Time`)
	return s
}

func (s *sampler) close() { s.query.close() }

func (s *sampler) sample() Sample {
	s.query.collect()
	now := time.Now()
	elapsed := now.Sub(s.at)
	first := s.at.IsZero()
	s.at = now

	out := Sample{
		Host: s.host, Uptime: int64(windows.DurationSinceBoot() / time.Second),
		CPU:    CPU{Name: s.cpu, Physical: s.physical, Logical: runtime.NumCPU()},
		Memory: memory(),
		Disk:   Disk{Drive: s.drive, Read: value(s.read), Write: value(s.write)},
	}
	processors := readProcessors(runtime.NumCPU())
	out.CPU.Total, out.CPU.Cores = loads(s.processors, processors)
	s.processors = processors
	if base, speed := value(s.frequency), value(s.speed); base != nil && speed != nil && *base > 0 && *speed > 0 {
		mhz := *base * *speed / 100
		out.CPU.MHz = &mhz
	}
	if idle := value(s.idle); idle != nil {
		active := percent(100-*idle, 100)
		out.Disk.Active = &active
	}
	out.Disk.Free, out.Disk.Total = space(s.drive)
	out.Network = s.network(elapsed)
	var gpu gpuLoads
	out.GPU, gpu = s.gpu()
	s.programs(&out, gpu, elapsed, first)
	return out
}

func (s *sampler) network(elapsed time.Duration) *Network {
	row, err := route()
	if err != nil {
		s.card = 0
		return nil
	}
	n := &Network{
		Name: windows.UTF16ToString(row.Alias[:]), Model: windows.UTF16ToString(row.Description[:]),
		Type: "other",
	}
	// Listing the addresses costs more than all the rest of the network.
	if s.card != row.InterfaceIndex || time.Since(s.asked) > addressAge {
		s.ip, s.asked = address(row.InterfaceIndex), time.Now()
	}
	n.IP = s.ip
	switch row.Type {
	case ifWifi:
		n.Type = "wifi"
	case ifEthernet:
		n.Type = "ethernet"
	}
	// Some virtual cards give all the bits set, or nothing.
	if speed := row.ReceiveLinkSpeed; speed > 0 && speed < 1<<62 {
		n.Link = &speed
	}
	// The counters of another card cannot be compared.
	if s.card == row.InterfaceIndex && row.InOctets >= s.received && row.OutOctets >= s.sent && elapsed > 0 {
		down := float64(row.InOctets-s.received) / elapsed.Seconds()
		up := float64(row.OutOctets-s.sent) / elapsed.Seconds()
		n.Down, n.Up = &down, &up
	}
	s.card, s.received, s.sent = row.InterfaceIndex, row.InOctets, row.OutOctets
	return n
}

func (s *sampler) gpu() (*GPU, gpuLoads) {
	engines := newGPULoads()
	read := values(s.engines, &s.items, engines.add) == nil
	if len(s.cards) == 0 {
		return nil, engines
	}
	ids := make([]string, len(s.cards))
	for i, c := range s.cards {
		ids[i] = c.id
	}
	card := s.cards[engines.busiest(ids)]
	g := &GPU{Name: card.name}
	if read {
		load := engines.adapters[card.id]
		g.Load = &load
	}
	used := func(counter uintptr) *uint64 {
		var sum *uint64
		_ = values(counter, &s.items, func(instance string, value float64) {
			if adapterOf(instance) == card.id {
				if sum == nil {
					sum = new(uint64)
				}
				*sum += uint64(value)
			}
		})
		return sum
	}
	g.Dedicated, g.Shared = used(s.dedicated), used(s.shared)
	if card.dedicated > 0 {
		g.DedicatedTotal = &card.dedicated
	}
	if card.shared > 0 {
		g.SharedTotal = &card.shared
	}
	return g, engines
}

// programs groups the processes by executable file.
func (s *sampler) programs(out *Sample, gpu gpuLoads, elapsed time.Duration, first bool) {
	list := listProcesses(&s.processBuffer)
	own := ownProcesses(list, windows.GetCurrentProcessId())
	// Time that all the processors gave since the last sample, in 100 ns.
	all := float64(elapsed/100) * float64(out.CPU.Logical)
	busy := make(map[processKey]int64, len(list))
	known := make(map[processKey]seen, len(list))
	groups := map[string]*Program{}
	var mine Usage
	var mineCPU float64
	now := time.Now()
	heaviest := map[string]uint64{}
	for _, p := range list {
		key := processKey{p.id, p.created}
		busy[key] = p.busy
		info, ok := s.known[key]
		if !ok {
			info = s.judge.look(p)
		}
		known[key] = info
		id := programID(p, own)
		g := groups[id]
		if g == nil {
			g = &Program{ID: id}
			if !first {
				g.CPU = new(float64)
			}
			groups[id] = g
		}
		if g.CPU != nil && all > 0 {
			// A process that was not there before started since then.
			share := percent(float64(p.busy-s.busy[key]), all)
			*g.CPU = min(100, *g.CPU+share)
			if own[p.id] {
				mineCPU += share
			}
		}
		g.Memory += p.memory
		g.Threads += p.threads
		g.Handles += p.handles
		if load, ok := gpu.processes[p.id]; ok {
			if g.GPU == nil {
				g.GPU = new(float64)
			}
			*g.GPU = min(100, *g.GPU+load)
		}
		if p.created > 0 {
			g.Age = max(g.Age, now.Unix()-(p.created-filetimeEpoch)/10_000_000)
		}
		g.Processes = append(g.Processes, ProcessID{p.id, strconv.FormatInt(p.created, 10)})
		refused := info.refused
		if own[p.id] {
			refused = RefusedOwn
			mine.Memory += p.memory
			mine.Processes++
		}
		g.Refused = worst(g.Refused, refused)
		// The name and file of the group are those of its heaviest process.
		if p.memory >= heaviest[id] {
			heaviest[id] = p.memory
			g.Path = cmp.Or(info.path, g.Path)
			g.Name = p.name
		}
	}
	s.busy, s.known = busy, known
	for _, g := range groups {
		if g.ID == ownID {
			g.Name = "TiviLauncher"
		} else {
			g.Name = s.name(g.Path, g.Name)
		}
		out.Programs = append(out.Programs, *g)
	}
	sortPrograms(out.Programs)
	if mine.Processes > 0 {
		if !first {
			mineCPU = min(100, mineCPU)
			mine.CPU = &mineCPU
		}
		out.Own = &mine
	}
}

func (s *sampler) name(path, file string) string {
	fallback := strings.TrimSuffix(file, ".exe")
	if path == "" {
		return fallback
	}
	name, ok := s.names[path]
	if !ok {
		name = cmp.Or(description(path), fallback)
		s.names[path] = name
	}
	return name
}
