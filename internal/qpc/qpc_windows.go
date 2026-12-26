// Package qpc exposes the Windows performance counter as a time.Duration, the
// clock shared by ETW timestamps, the keyboard hook and latency measurements.
package qpc

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32    = windows.NewLazySystemDLL("kernel32.dll")
	procCounter = kernel32.NewProc("QueryPerformanceCounter")
	frequency   = queryFrequency()
)

func queryFrequency() int64 {
	// Neither query can fail on any supported version of Windows.
	var f int64
	_, _, _ = kernel32.NewProc("QueryPerformanceFrequency").Call(uintptr(unsafe.Pointer(&f)))
	return f
}

// Now returns the time elapsed since the counter's origin (roughly, boot).
func Now() time.Duration {
	var ticks int64
	_, _, _ = procCounter.Call(uintptr(unsafe.Pointer(&ticks)))
	return FromTicks(ticks)
}

// FromTicks converts a raw counter value, such as an ETW timestamp.
func FromTicks(ticks int64) time.Duration {
	return convert(ticks, frequency)
}

// convert splits off whole seconds first: ticks*1e9 overflows after 15 minutes at 10 MHz.
func convert(ticks, freq int64) time.Duration {
	seconds, rest := ticks/freq, ticks%freq
	return time.Duration(seconds)*time.Second + time.Duration(rest*int64(time.Second)/freq)
}
