package stats

import (
	"bytes"
	"unsafe"

	"github.com/ebitengine/purego"
)

// nvidiaCards asks the driver of NVIDIA, which tells nothing in /sys.
type nvidiaCards interface {
	read(address string, g *GPU)
	close()
}

// nvml is the management library of the driver, from nvml.h.
type nvml struct {
	handle      uintptr
	shutdown    func() int32
	byBus       func(address string, device *uintptr) int32
	name        func(device uintptr, name *byte, length uint32) int32
	utilization func(device uintptr, out *nvmlUtilization) int32
	memory      func(device uintptr, out *nvmlMemory) int32
}

type nvmlUtilization struct{ gpu, _ uint32 }

type nvmlMemory struct{ total, _, used uint64 }

// openNVML returns nil on a PC without the library.
func openNVML() nvidiaCards {
	handle, err := purego.Dlopen("libnvidia-ml.so.1", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil
	}
	n := &nvml{handle: handle}
	var start func() int32
	for name, f := range map[string]any{
		"nvmlInit_v2": &start, "nvmlShutdown": &n.shutdown, "nvmlDeviceGetHandleByPciBusId_v2": &n.byBus,
		"nvmlDeviceGetName": &n.name, "nvmlDeviceGetUtilizationRates": &n.utilization, "nvmlDeviceGetMemoryInfo": &n.memory,
	} {
		symbol, err := purego.Dlsym(handle, name)
		if err != nil {
			_ = purego.Dlclose(handle)
			return nil
		}
		purego.RegisterFunc(f, symbol)
	}
	if start() != 0 { // the library of a driver that is not loaded
		_ = purego.Dlclose(handle)
		return nil
	}
	return n
}

func (n *nvml) read(address string, g *GPU) {
	var device uintptr
	if n.byBus(address, &device) != 0 {
		return
	}
	var name [96]byte
	if n.name(device, unsafe.SliceData(name[:]), uint32(len(name))) == 0 {
		text, _, _ := bytes.Cut(name[:], []byte{0})
		g.Name = string(text)
	}
	var u nvmlUtilization
	if n.utilization(device, &u) == 0 {
		load := float64(min(u.gpu, 100))
		g.Load = &load
	}
	var m nvmlMemory
	if n.memory(device, &m) == 0 {
		g.Dedicated, g.DedicatedTotal = &m.used, &m.total
	}
}

func (n *nvml) close() {
	n.shutdown()
	_ = purego.Dlclose(n.handle)
}
