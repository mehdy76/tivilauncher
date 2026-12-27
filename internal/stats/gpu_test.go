package stats

import "testing"

func TestGPULoads(t *testing.T) {
	g := newGPULoads()
	g.add("pid_10_luid_0x00000000_0x0000D1F3_phys_0_eng_0_engtype_3D", 30)
	g.add("pid_11_luid_0x00000000_0x0000D1F3_phys_0_eng_0_engtype_3D", 25)
	g.add("pid_10_luid_0x00000000_0x0000D1F3_phys_0_eng_3_engtype_VideoDecode", 40)
	g.add("pid_12_luid_0x00000000_0x0000AAAA_phys_0_eng_0_engtype_3D", 58)
	g.add("nonsense", 90)
	first, second := "luid_0x00000000_0x0000d1f3", "luid_0x00000000_0x0000aaaa"
	if g.adapters[first] != 55 || g.adapters[second] != 58 {
		t.Errorf("adapters = %v", g.adapters)
	}
	if g.processes[10] != 40 || g.processes[11] != 25 {
		t.Errorf("processes = %v", g.processes)
	}
	// 3 points more are not enough to change.
	if at := g.busiest([]string{first, second}); at != 0 {
		t.Errorf("busiest = %d", at)
	}
	if at := g.busiest([]string{"luid_other", second}); at != 1 {
		t.Errorf("busiest = %d", at)
	}
}
