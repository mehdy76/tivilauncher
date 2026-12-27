package voice

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// enoughCores is from how many cores the accurate model answers within about
// four seconds; see the measures of docs/voice.md.
const enoughCores = 12

// Powerful tells whether this PC can use the accurate model.
var Powerful = sync.OnceValue(func() bool { return cores() >= enoughCores })

var logicalProcessorInformation = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetLogicalProcessorInformation")

// processorInformation is SYSTEM_LOGICAL_PROCESSOR_INFORMATION.
type processorInformation struct {
	mask         uintptr
	relationship uint32
	_            [2]uint64 // aligned as in C on 64 bits
}

// cores counts the real ones: two threads of the same core hardly help here.
func cores() (n int) {
	var size uint32
	_, _, _ = logicalProcessorInformation.Call(0, uintptr(unsafe.Pointer(&size)))
	each := uint32(unsafe.Sizeof(processorInformation{}))
	if size < each {
		return 0
	}
	list := make([]processorInformation, size/each)
	if ok, _, _ := logicalProcessorInformation.Call(uintptr(unsafe.Pointer(&list[0])), uintptr(unsafe.Pointer(&size))); ok == 0 {
		return 0
	}
	for _, p := range list {
		if p.relationship == 0 { // RelationProcessorCore
			n++
		}
	}
	return n
}
