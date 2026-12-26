package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"

	"tivilauncher/brand"
)

const (
	typeIcon      = 3
	typeGroupIcon = 14
	neutral       = 0 // language
)

// iconNames are where Windows' dialogs and Wails look for the icon of a program.
var iconNames = []uint16{3, 32512}

var (
	kernel32           = windows.NewLazySystemDLL("kernel32.dll")
	procBeginUpdate    = kernel32.NewProc("BeginUpdateResourceW")
	procUpdateResource = kernel32.NewProc("UpdateResourceW")
	procEndUpdate      = kernel32.NewProc("EndUpdateResourceW")
)

// addIcon gives its icon to a program that Go has built.
func addIcon(path string) (err error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	update, _, callErr := procBeginUpdate.Call(uintptr(unsafe.Pointer(name)), 0)
	if update == 0 {
		return fmt.Errorf("%s: %w", path, callErr)
	}
	defer func() {
		discard := uintptr(0)
		if err != nil {
			discard = 1
		}
		if ok, _, callErr := procEndUpdate.Call(update, discard); ok == 0 {
			err = errors.Join(err, fmt.Errorf("%s: %w", path, callErr))
		}
	}()
	add := func(kind, id uint16, data []byte) error {
		if ok, _, err := procUpdateResource.Call(update, uintptr(kind), uintptr(id), neutral,
			uintptr(unsafe.Pointer(&data[0])), uintptr(len(data))); ok == 0 {
			return err
		}
		return nil
	}
	sizes := []int{16, 24, 32, 48, 256}
	group := binary.LittleEndian.AppendUint16([]byte{0, 0, 1, 0}, uint16(len(sizes))) // GRPICONDIR
	for i, size := range sizes {
		data, err := brand.Icons.ReadFile(fmt.Sprintf("icone/icone-%d.png", size))
		if err != nil {
			return err
		}
		id := uint16(i + 1)
		if err := add(typeIcon, id, data); err != nil {
			return err
		}
		group = append(group, uint8(size), uint8(size), 0, 0, 1, 0, 32, 0) // 256 is written 0
		group = binary.LittleEndian.AppendUint32(group, uint32(len(data)))
		group = binary.LittleEndian.AppendUint16(group, id)
	}
	for _, id := range iconNames {
		if err := add(typeGroupIcon, id, group); err != nil {
			return err
		}
	}
	return nil
}
