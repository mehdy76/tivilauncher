package main

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"tivilauncher/internal/remote"
)

// targetP95 is the limit above which the project falls back to a hardware bridge.
const targetP95 = 100 * time.Millisecond

// percentile uses the nearest-rank method. sorted must not be empty.
func percentile(sorted []time.Duration, p int) time.Duration {
	rank := (len(sorted)*p + 99) / 100
	return sorted[max(rank, 1)-1]
}

// diagnosis accumulates what --diagnose reports. It holds the remote's own
// buttons only, never another device's keys.
type diagnosis struct {
	latencies []time.Duration // injected presses only
	presses   map[remote.Button]int
	otherHIDs int // reports ignored because of their attribute handle
}

func newDiagnosis() *diagnosis {
	return &diagnosis{presses: make(map[remote.Button]int)}
}

func (d *diagnosis) total() int {
	total := 0
	for _, n := range d.presses {
		total += n
	}
	return total
}

func (d *diagnosis) press(b remote.Button, latency time.Duration, injected bool) {
	d.presses[b]++
	if injected {
		d.latencies = append(d.latencies, latency)
	}
}

func (d *diagnosis) write(w io.Writer, stats remote.Stats) error {
	var out strings.Builder
	fmt.Fprintf(&out, "\npresses            %d\n", d.total())
	var missing []string
	for _, b := range remote.AllButtons() {
		if d.presses[b] == 0 {
			missing = append(missing, b.String())
		}
	}
	if len(missing) == 0 {
		fmt.Fprintln(&out, "buttons            all 11 seen")
	} else {
		fmt.Fprintf(&out, "buttons not seen   %s\n", strings.Join(missing, ", "))
	}
	fmt.Fprintf(&out, "ghosts suppressed  %d\n", stats.GhostsSuppressed)
	fmt.Fprintf(&out, "keys replayed      %d (0 expected if no keyboard was used)\n", stats.KeysReplayed)
	fmt.Fprintf(&out, "forced releases    %d\n", stats.ForcedReleases)
	fmt.Fprintf(&out, "other reports      %d\n", d.otherHIDs)
	if len(d.latencies) > 0 {
		sorted := slices.Sorted(slices.Values(d.latencies))
		p95 := percentile(sorted, 95)
		verdict := "within target"
		if p95 > targetP95 {
			verdict = "ABOVE TARGET"
		}
		fmt.Fprintf(&out, "latency (%d keys)  median %s  p95 %s  max %s\n",
			len(sorted), ms(percentile(sorted, 50)), ms(p95), ms(sorted[len(sorted)-1]))
		fmt.Fprintf(&out, "verdict            p95 %s (%s)\n", verdict, ms(targetP95))
	}
	_, err := io.WriteString(w, out.String())
	return err
}

func ms(d time.Duration) string {
	return fmt.Sprintf("%.1f ms", float64(d)/float64(time.Millisecond))
}
