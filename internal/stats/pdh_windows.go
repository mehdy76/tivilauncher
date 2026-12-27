package stats

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The performance counters of Windows, asked by their English names: those of
// this PC may be in another language.
var (
	pdh             = windows.NewLazySystemDLL("pdh.dll")
	procOpenQuery   = pdh.NewProc("PdhOpenQueryW")
	procAddCounter  = pdh.NewProc("PdhAddEnglishCounterW")
	procCollect     = pdh.NewProc("PdhCollectQueryData")
	procValue       = pdh.NewProc("PdhGetFormattedCounterValue")
	procValues      = pdh.NewProc("PdhGetFormattedCounterArrayW")
	procCloseQuery  = pdh.NewProc("PdhCloseQuery")
	errPdhNoCounter = fmt.Errorf("no such counter")
)

const (
	pdhDouble   = 0x200
	pdhNoCap100 = 0x8000
	pdhMoreData = 0x800007D2
)

// pdhValue is PDH_FMT_COUNTERVALUE with a double.
type pdhValue struct {
	status uint32
	value  float64
}

// pdhItem is PDH_FMT_COUNTERVALUE_ITEM_W.
type pdhItem struct {
	name  *uint16
	value pdhValue
}

type query struct{ handle uintptr }

func openQuery() (query, error) {
	var q query
	if r, _, _ := procOpenQuery.Call(0, 0, uintptr(unsafe.Pointer(&q.handle))); r != 0 {
		return q, fmt.Errorf("PdhOpenQuery: %#x", r)
	}
	return q, nil
}

// add returns 0 for a counter that this PC does not have.
func (q query) add(path string) uintptr {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil || q.handle == 0 {
		return 0
	}
	var counter uintptr
	if r, _, _ := procAddCounter.Call(q.handle, uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&counter))); r != 0 {
		return 0
	}
	return counter
}

func (q query) collect() {
	if q.handle != 0 {
		_, _, _ = procCollect.Call(q.handle)
	}
}

func (q query) close() {
	if q.handle != 0 {
		_, _, _ = procCloseQuery.Call(q.handle)
	}
}

// value is nil when the counter has none yet: rates need two samples.
func value(counter uintptr) *float64 {
	if counter == 0 {
		return nil
	}
	var v pdhValue
	r, _, _ := procValue.Call(counter, pdhDouble|pdhNoCap100, 0, uintptr(unsafe.Pointer(&v)))
	if r != 0 || v.status > 1 { // 0 is valid data, 1 new data
		return nil
	}
	return &v.value
}

// values calls each for every instance of a counter with a wildcard. buffer is
// kept from one sample to the next.
func values(counter uintptr, buffer *[]pdhItem, each func(instance string, value float64)) error {
	if counter == 0 {
		return errPdhNoCounter
	}
	// The instances may grow between the two calls.
	for range 3 {
		size, count := uint32(len(*buffer))*uint32(unsafe.Sizeof(pdhItem{})), uint32(0)
		var first uintptr
		if len(*buffer) > 0 {
			first = uintptr(unsafe.Pointer(&(*buffer)[0]))
		}
		r, _, _ := procValues.Call(counter, pdhDouble|pdhNoCap100, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), first)
		switch uint32(r) {
		case 0:
			for _, item := range (*buffer)[:count] {
				if item.value.status <= 1 {
					each(windows.UTF16PtrToString(item.name), item.value.value)
				}
			}
			return nil
		case pdhMoreData:
			// The names are in the same buffer, after the items.
			*buffer = make([]pdhItem, size/uint32(unsafe.Sizeof(pdhItem{}))+64)
		default:
			return fmt.Errorf("PdhGetFormattedCounterArray: %#x", r)
		}
	}
	return fmt.Errorf("PdhGetFormattedCounterArray: the instances keep changing")
}
