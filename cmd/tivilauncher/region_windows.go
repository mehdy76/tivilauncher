package main

import (
	"regexp"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetUserDefaultGeoName = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultGeoName")

var country = regexp.MustCompile(`^[A-Z]{2}$`)

// region returns the country chosen in Windows, as two letters, or "" when it is a
// larger part of the world.
func region() string {
	var name [16]uint16
	if n, _, _ := procGetUserDefaultGeoName.Call(uintptr(unsafe.Pointer(&name[0])), uintptr(len(name))); n == 0 {
		return ""
	}
	if text := windows.UTF16ToString(name[:]); country.MatchString(text) {
		return text
	}
	return ""
}
