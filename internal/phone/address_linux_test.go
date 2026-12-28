package phone

import "testing"

func TestParseRoutes(t *testing.T) {
	const table = "Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\tMTU\tWindow\tIRTT\n" +
		"wlp2s0\t00000000\tFE01A8C0\t0003\t0\t0\t600\t00000000\t0\t0\t0\n" +
		"wlp2s0\t0001A8C0\t00000000\t0001\t0\t0\t600\t00FFFFFF\t0\t0\t0\n" +
		"gone\t00000000\tFE01A8C0\t0003\t0\t0\t1\t00000000\t0\t0\t0\n" +
		"eth0\t00000000\t0101A8C0\t0002\t0\t0\t1\t00000000\t0\t0\t0\n"
	got := parseRoutes(table, func(name string) (int, bool) { return 3, name != "gone" })
	if len(got) != 1 || got[0].gateway.String() != "192.168.1.254" || got[0].card != 3 || got[0].metric != 600 {
		t.Errorf("%+v", got)
	}
}
