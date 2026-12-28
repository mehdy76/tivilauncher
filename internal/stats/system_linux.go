package stats

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// text is the content of a small file, "" when it cannot be read.
func text(parts ...string) string {
	data, err := os.ReadFile(filepath.Join(parts...))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// number reads a file that holds one.
func number(parts ...string) (uint64, bool) {
	n, err := strconv.ParseUint(text(parts...), 10, 64)
	return n, err == nil
}

func optional(parts ...string) *uint64 {
	if n, ok := number(parts...); ok {
		return &n
	}
	return nil
}

func (m machine) uptime() float64 {
	first, _, _ := strings.Cut(text(m.proc, "uptime"), " ")
	seconds, _ := strconv.ParseFloat(first, 64)
	return seconds
}

// processorTimes is a line of /proc/stat.
type processorTimes struct{ idle, all uint64 }

// readProcessors returns the times of each logical processor, and their count.
func (m machine) readProcessors() ([]processorTimes, int) {
	var times []processorTimes
	for line := range strings.Lines(text(m.proc, "stat")) {
		f := strings.Fields(line)
		if len(f) < 5 || !strings.HasPrefix(f[0], "cpu") || f[0] == "cpu" {
			continue
		}
		var t processorTimes
		// Guest time, after the eighth, is already counted in user time.
		for i, field := range f[1:min(len(f), 9)] {
			n, _ := strconv.ParseUint(field, 10, 64)
			t.all += n
			if i == 3 || i == 4 { // idle, iowait
				t.idle += n
			}
		}
		times = append(times, t)
	}
	return times, len(times)
}

// loads compares two readings: the share of the time each processor was busy, and
// that of all together.
func loads(before, after []processorTimes) (total *float64, cores []float64) {
	if len(before) != len(after) || len(after) == 0 {
		return nil, nil
	}
	var busy, all float64
	for i, now := range after {
		elapsed := float64(now.all) - float64(before[i].all)
		worked := elapsed - (float64(now.idle) - float64(before[i].idle))
		if elapsed <= 0 {
			return nil, nil
		}
		cores = append(cores, percent(worked, elapsed))
		busy, all = busy+worked, all+elapsed
	}
	sum := percent(busy, all)
	return &sum, cores
}

func percent(part, whole float64) float64 { return max(0, min(100, 100*part/whole)) }

// values reads lines such as "MemTotal:  16 kB" or "model name : x", the first
// value of each name winning.
func values(content string) map[string]string {
	found := map[string]string{}
	for line := range strings.Lines(content) {
		name, value, ok := strings.Cut(line, ":")
		name = strings.TrimSpace(name)
		if _, known := found[name]; ok && !known {
			found[name] = strings.TrimSpace(value)
		}
	}
	return found
}

func (m machine) processorName() string {
	return values(text(m.proc, "cpuinfo"))["model name"]
}

func (m machine) cpus() []string {
	found, _ := filepath.Glob(filepath.Join(m.sys, "devices/system/cpu/cpu[0-9]*"))
	return found
}

// physicalCores returns 0 when the kernel does not tell.
func (m machine) physicalCores() int {
	cores := map[string]bool{}
	for _, cpu := range m.cpus() {
		core := text(cpu, "topology/core_id")
		if core != "" {
			cores[text(cpu, "topology/physical_package_id")+" "+core] = true
		}
	}
	return len(cores)
}

// frequency is the mean of the processors, in MHz.
func (m machine) frequency() *float64 {
	var sum float64
	count := 0
	for _, cpu := range m.cpus() {
		if khz, ok := number(cpu, "cpufreq/scaling_cur_freq"); ok {
			sum += float64(khz) / 1000
			count++
		}
	}
	if count == 0 {
		return nil
	}
	mean := sum / float64(count)
	return &mean
}

func (m machine) memory() *Memory {
	found := values(text(m.proc, "meminfo"))
	bytes := func(name string) *uint64 {
		n, err := strconv.ParseUint(strings.TrimSuffix(found[name], " kB"), 10, 64)
		if err != nil {
			return nil
		}
		n *= 1024
		return &n
	}
	total, available := bytes("MemTotal"), bytes("MemAvailable")
	if total == nil || available == nil || *available > *total {
		return nil
	}
	return &Memory{Total: *total, Used: *total - *available,
		Committed: bytes("Committed_AS"), CommitLimit: bytes("CommitLimit"), Cached: bytes("Cached")}
}
