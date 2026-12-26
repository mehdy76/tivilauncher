// Package dllguard makes Windows look for DLLs in its own directory only, not
// next to the program: the installer runs elevated from the downloads, where any
// program could have put one.
//
// Go initialises packages in the order of their import path, once what they
// import is ready. This one imports almost nothing, and is a module of its own
// for its path to come before "github.com": some packages there load DLLs while
// they are initialised.
package dllguard

import "syscall"

const loadLibrarySearchSystem32 = 0x800

func init() {
	set := syscall.NewLazyDLL("kernel32.dll").NewProc("SetDefaultDllDirectories")
	if ok, _, err := set.Call(loadLibrarySearchSystem32); ok == 0 {
		panic(err)
	}
}
