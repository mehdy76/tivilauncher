package stats

import (
	"strconv"
	"strings"
)

// engine is one instance of the counters of the graphics engines, such as
// "pid_1234_luid_0x00000000_0x0000D1F3_phys_0_eng_0_engtype_3D".
type engine struct {
	process uint32
	adapter string // its LUID
	name    string // without the process
}

func parseEngine(instance string) (engine, bool) {
	rest, found := strings.CutPrefix(instance, "pid_")
	pid, name, ok := strings.Cut(rest, "_")
	id, err := strconv.ParseUint(pid, 10, 32)
	adapter := adapterOf(name)
	if !found || !ok || err != nil || adapter == "" {
		return engine{}, false
	}
	return engine{uint32(id), adapter, name}, true
}

// adapterOf returns the "luid_0x…_0x…" that an instance starts with.
func adapterOf(instance string) string {
	parts := strings.SplitN(instance, "_", 4)
	if len(parts) < 3 || parts[0] != "luid" {
		return ""
	}
	return strings.ToLower(strings.Join(parts[:3], "_"))
}

// gpuLoads adds up the engines as the Task Manager does: an adapter is as busy as
// its busiest engine, and so is a process.
type gpuLoads struct {
	engines   map[string]float64 // of every process together
	adapters  map[string]float64
	processes map[uint32]float64
}

func newGPULoads() gpuLoads {
	return gpuLoads{engines: map[string]float64{}, adapters: map[string]float64{}, processes: map[uint32]float64{}}
}

func (g gpuLoads) add(instance string, load float64) {
	e, ok := parseEngine(instance)
	if !ok {
		return
	}
	g.engines[e.name] += load
	g.adapters[e.adapter] = min(100, max(g.adapters[e.adapter], g.engines[e.name]))
	g.processes[e.process] = min(100, max(g.processes[e.process], load))
}

// busiest is the adapter to show: the first one, unless another clearly works more.
func (g gpuLoads) busiest(adapters []string) int {
	best, most := 0, 0.0
	for i, id := range adapters {
		if i == 0 {
			most = g.adapters[id]
		} else if g.adapters[id] > most+5 {
			best, most = i, g.adapters[id]
		}
	}
	return best
}
