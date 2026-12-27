package stats

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	kernel32            = windows.NewLazySystemDLL("kernel32.dll")
	procMemoryStatus    = kernel32.NewProc("GlobalMemoryStatusEx")
	procProcessorInfo   = kernel32.NewProc("GetLogicalProcessorInformationEx")
	procCritical        = kernel32.NewProc("IsProcessCritical")
	procPerformanceInfo = windows.NewLazySystemDLL("psapi.dll").NewProc("GetPerformanceInfo")
)

// memoryStatus is MEMORYSTATUSEX.
type memoryStatus struct {
	length, load                       uint32
	totalPhys, availPhys               uint64
	totalPageFile, availPageFile       uint64
	totalVirtual, availVirtual, extend uint64
}

// performanceInfo is PERFORMANCE_INFORMATION, in pages.
type performanceInfo struct {
	size                                     uint32
	commitTotal, commitLimit, commitPeak     uintptr
	physicalTotal, physicalAvailable         uintptr
	systemCache                              uintptr
	kernelTotal, kernelPaged, kernelNonpaged uintptr
	pageSize                                 uintptr
	handleCount, processCount, threadCount   uint32
}

func memory() *Memory {
	status := memoryStatus{}
	status.length = uint32(unsafe.Sizeof(status))
	if r, _, _ := procMemoryStatus.Call(uintptr(unsafe.Pointer(&status))); r == 0 {
		return nil
	}
	m := &Memory{Total: status.totalPhys, Used: status.totalPhys - status.availPhys}
	info := performanceInfo{}
	info.size = uint32(unsafe.Sizeof(info))
	if r, _, _ := procPerformanceInfo.Call(uintptr(unsafe.Pointer(&info)), uintptr(info.size)); r != 0 {
		page := uint64(info.pageSize)
		committed, limit, cached := uint64(info.commitTotal)*page, uint64(info.commitLimit)*page, uint64(info.systemCache)*page
		m.Committed, m.CommitLimit, m.Cached = &committed, &limit, &cached
	}
	return m
}

// processorTimes is SYSTEM_PROCESSOR_PERFORMANCE_INFORMATION, in 100 ns. The
// time of the kernel includes the idle one.
type processorTimes struct {
	idle, kernel, user int64
	reserved           [2]int64
	interrupts         uint32
}

func readProcessors(count int) []processorTimes {
	times := make([]processorTimes, count)
	var written uint32
	err := windows.NtQuerySystemInformation(windows.SystemProcessorPerformanceInformation,
		unsafe.Pointer(&times[0]), uint32(count)*uint32(unsafe.Sizeof(times[0])), &written)
	if err != nil {
		return nil
	}
	return times[:written/uint32(unsafe.Sizeof(times[0]))]
}

// loads compares two readings: the share of the time each processor was busy, and
// that of all together.
func loads(before, after []processorTimes) (total *float64, cores []float64) {
	if len(before) != len(after) || len(after) == 0 {
		return nil, nil
	}
	var busy, all int64
	for i, now := range after {
		elapsed := now.kernel + now.user - before[i].kernel - before[i].user
		worked := elapsed - (now.idle - before[i].idle)
		if elapsed <= 0 {
			return nil, nil
		}
		cores = append(cores, percent(float64(worked), float64(elapsed)))
		busy, all = busy+worked, all+elapsed
	}
	sum := percent(float64(busy), float64(all))
	return &sum, cores
}

func percent(part, whole float64) float64 { return max(0, min(100, 100*part/whole)) }

// physicalCores returns 0 when Windows does not tell.
func physicalCores() int {
	const relationProcessorCore = 0
	var size uint32
	_, _, _ = procProcessorInfo.Call(relationProcessorCore, 0, uintptr(unsafe.Pointer(&size)))
	if size == 0 {
		return 0
	}
	buffer := make([]byte, size)
	if r, _, _ := procProcessorInfo.Call(relationProcessorCore, uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&size))); r == 0 {
		return 0
	}
	cores := 0
	// Records of various sizes, the size being their second word.
	for at := uint32(0); at+8 <= size; cores++ {
		length := *(*uint32)(unsafe.Pointer(&buffer[at+4]))
		if length == 0 {
			break
		}
		at += length
	}
	return cores
}

func processorName() string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	name, _, _ := key.GetStringValue("ProcessorNameString")
	return name
}

// Kinds of interface, from ipifcons.h.
const (
	ifEthernet = 6
	ifWifi     = 71
)

// route returns the card that leads to the Internet, with its counters. Looking
// in the table of routes sends nothing.
func route() (*windows.MibIfRow2, error) {
	row := &windows.MibIfRow2{}
	if err := windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: [4]byte{1, 1, 1, 1}}, &row.InterfaceIndex); err != nil {
		return nil, err
	}
	return row, windows.GetIfEntry2Ex(windows.MibIfEntryNormal, row)
}

// address returns the IPv4 address of a card, or "".
func address(index uint32) string {
	size := uint32(16 << 10)
	for range 3 {
		buffer := make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buffer[0]))
		const skip = windows.GAA_FLAG_SKIP_ANYCAST | windows.GAA_FLAG_SKIP_MULTICAST | windows.GAA_FLAG_SKIP_DNS_SERVER
		err := windows.GetAdaptersAddresses(windows.AF_INET, skip, 0, first, &size)
		if errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) {
			continue
		}
		if err != nil {
			return ""
		}
		for card := first; card != nil; card = card.Next {
			if card.IfIndex != index {
				continue
			}
			for u := card.FirstUnicastAddress; u != nil; u = u.Next {
				if ip := u.Address.IP(); ip != nil {
					return ip.String()
				}
			}
		}
		return ""
	}
	return ""
}

// space returns the free and whole size of a drive such as "C:".
func space(drive string) (free, total *uint64) {
	name, err := windows.UTF16PtrFromString(drive + `\`)
	if err != nil {
		return nil, nil
	}
	var available, size uint64
	if windows.GetDiskFreeSpaceEx(name, &available, &size, nil) != nil {
		return nil, nil
	}
	return &available, &size
}
