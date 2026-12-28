package speech

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	library        = "sherpa-onnx-c-api.dll"
	runtimeLibrary = "onnxruntime.dll"
)

// engine is the library with its model. It serves one goroutine.
type engine struct {
	generate, free, destroy *windows.Proc
	handle                  uintptr
	callback                uintptr
	heard                   func([]float32) // of the sentence being said
}

// load reads the model of the current directory: the names given to the library
// are then plain, whatever the name of the user.
func load() (*engine, error) {
	dir, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	const flags = windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR | windows.LOAD_LIBRARY_SEARCH_SYSTEM32
	path := filepath.Join(dir, library)
	module, err := windows.LoadLibraryEx(path, 0, flags)
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", path, err)
	}
	dll := &windows.DLL{Name: path, Handle: module}
	var procs [4]*windows.Proc
	for i, name := range []string{
		"SherpaOnnxCreateOfflineTts", "SherpaOnnxOfflineTtsGenerateWithConfig",
		"SherpaOnnxDestroyOfflineTtsGeneratedAudio", "SherpaOnnxDestroyOfflineTts",
	} {
		if procs[i], err = dll.FindProc(name); err != nil {
			return nil, err
		}
	}
	config, err := modelConfig(windows.BytePtrFromString)
	if err != nil {
		return nil, err
	}
	handle, _, _ := procs[0].Call(uintptr(unsafe.Pointer(config)))
	if handle == 0 {
		return nil, errors.New("the model of the voices does not load")
	}
	e := &engine{generate: procs[1], free: procs[2], destroy: procs[3], handle: handle}
	// The third argument is a float, which Go cannot receive: it comes in another
	// register, and this one holds nothing.
	e.callback = windows.NewCallback(func(samples *float32, n, _, _ uintptr) uintptr {
		if e.heard != nil && samples != nil && int32(n) > 0 {
			e.heard(slices.Clone(unsafe.Slice(samples, int32(n))))
		}
		return 1
	})
	return e, nil
}

func (e *engine) close() { _, _, _ = e.destroy.Call(e.handle) }

// say gives the sound of a sentence to heard, piece by piece, in the voice of a
// recording.
func (e *engine) say(sentence string, voice sound, heard func([]float32)) error {
	text, err := windows.BytePtrFromString(sentence)
	if err != nil {
		return err
	}
	config, err := generation(voice, windows.BytePtrFromString)
	if err != nil {
		return err
	}
	e.heard = heard
	defer func() { e.heard = nil }()
	audio, _, _ := e.generate.Call(e.handle, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(config)), e.callback, 0)
	if audio == 0 {
		return errors.New("no sound for this sentence")
	}
	_, _, _ = e.free.Call(audio)
	return nil
}
