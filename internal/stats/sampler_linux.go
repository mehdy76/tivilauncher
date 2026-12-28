package stats

import (
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// ticks are those of the times in /proc, always 100 a second.
const ticks = 100

// machine is where the PC is read. The tests have one made of files.
type machine struct {
	proc, sys    string
	pciIDs       string
	applications []string // folders of the .desktop files
	addresses    func() map[string]string
	space        func(path string) (free, total uint64, ok bool)
	nvidia       func() nvidiaCards
	now          func() time.Time
	self         int
	uid          int
}

func thisMachine() machine {
	return machine{
		proc: "/proc", sys: "/sys", pciIDs: "/usr/share/misc/pci.ids",
		applications: []string{"/usr/share/applications", "/usr/local/share/applications"},
		addresses:    addresses, space: space, nvidia: openNVML, now: time.Now,
		self: os.Getpid(), uid: os.Getuid(),
	}
}

// sampler holds what two samples are compared with. One is made when somebody
// starts looking, and dropped afterwards.
type sampler struct {
	machine
	host, cpu string
	physical  int
	cards     []graphics
	nvml      nvidiaCards
	at        time.Time
	times     []processorTimes
	busy      map[processKey]int64
	known     map[processKey]seen
	names     map[string]string // by file, from the .desktop files
	ips       map[string]string // of the cards, asked now and then
	asked     time.Time         // when
	octets    map[string]octets // of each card at the last sample
	disks     map[string]diskTimes
	engines   map[engineKey]uint64 // ns of each graphics client so far
}

// processKey tells a process from a later one with the same number.
type processKey struct {
	id      uint32
	created int64
}

func newSampler() *sampler { return newSamplerOn(thisMachine()) }

func newSamplerOn(m machine) *sampler {
	s := &sampler{
		machine: m, busy: map[processKey]int64{}, known: map[processKey]seen{},
		cpu: m.processorName(), physical: m.physicalCores(), names: m.applicationNames(),
	}
	s.host, _ = os.Hostname()
	s.cards = m.graphicsCards()
	for _, c := range s.cards {
		if c.vendor == vendorNVIDIA {
			s.nvml = m.nvidia()
			break
		}
	}
	return s
}

func (s *sampler) close() {
	if s.nvml != nil {
		s.nvml.close()
	}
}

func (s *sampler) sample() Sample {
	now := s.now()
	elapsed := now.Sub(s.at)
	first := s.at.IsZero()
	s.at = now
	if first {
		elapsed = 0
	}

	times, lines := s.readProcessors()
	out := Sample{
		Host: s.host, Uptime: int64(s.uptime()),
		CPU:    CPU{Name: s.cpu, Physical: s.physical, Logical: lines, MHz: s.frequency()},
		Memory: s.memory(),
	}
	out.CPU.Total, out.CPU.Cores = loads(s.times, times)
	s.times = times
	out.Disks = s.listDisks(elapsed)
	out.Networks = s.listNetworks(elapsed)
	list := s.listProcesses()
	var gpu gpuLoads
	out.GPU, gpu = s.gpu(list, elapsed)
	s.programs(&out, list, gpu, elapsed, first)
	return out
}

// programs groups the processes by executable file.
func (s *sampler) programs(out *Sample, list []process, gpu gpuLoads, elapsed time.Duration, first bool) {
	own := ownProcesses(list, uint32(s.self))
	judge := s.newJudge(list)
	// Time that all the processors gave since the last sample, in 100 ns.
	all := float64(elapsed/100) * float64(out.CPU.Logical)
	busy := make(map[processKey]int64, len(list))
	known := make(map[processKey]seen, len(list))
	groups := map[string]*Program{}
	var mine Usage
	var mineCPU float64
	heaviest := map[string]uint64{}
	uptime := s.uptime()
	for _, p := range list {
		key := processKey{p.id, p.created}
		busy[key] = p.busy
		info, ok := s.known[key]
		if !ok {
			info = judge.look(p)
		}
		known[key] = info
		p.memory, p.handles = s.memoryOf(p.id), s.handles(p.id)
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
		g.Age = max(g.Age, int64(uptime-float64(p.created)/ticks))
		g.Processes = append(g.Processes, ProcessID{p.id, strconv.FormatInt(p.created, 10)})
		refused := info.refused
		if own[p.id] {
			refused = RefusedOwn
			mine.Memory += p.memory
			mine.Processes++
		}
		g.Refused = worst(g.Refused, refused)
		// The name and file of the group are those of its heaviest process.
		if _, ok := heaviest[id]; !ok || p.memory >= heaviest[id] {
			heaviest[id] = p.memory
			if info.path != "" {
				g.Path = info.path
			}
			g.Name = p.name
		}
	}
	s.busy, s.known = busy, known
	for _, g := range groups {
		if g.ID == ownID {
			g.Name = "TiviLauncher"
		} else if name := s.names[base(g.Path)]; name != "" {
			g.Name = name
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

func base(path string) string { return path[strings.LastIndexByte(path, '/')+1:] }

// space returns the free and whole size of the volume mounted at path.
func space(path string) (free, total uint64, ok bool) {
	var s unix.Statfs_t
	if unix.Statfs(path, &s) != nil {
		return 0, 0, false
	}
	unit := uint64(s.Frsize)
	if unit == 0 {
		unit = uint64(s.Bsize)
	}
	return s.Bavail * unit, s.Blocks * unit, true
}
