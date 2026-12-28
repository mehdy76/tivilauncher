package speech

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

const (
	library        = "libsherpa-onnx-c-api.so"
	runtimeLibrary = "libonnxruntime.so"
)

// engine is the library with its model. It serves one goroutine.
type engine struct {
	generate func(handle uintptr, text *byte, config unsafe.Pointer, callback, arg uintptr) uintptr
	free     func(audio uintptr)
	destroy  func(handle uintptr)
	handle   uintptr
	callback uintptr
	heard    func([]float32) // of the sentence being said
}

// load reads the model of the current directory: the names given to the library
// are then plain, whatever the name of the user.
func load() (*engine, error) {
	dir, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	// The runtime first, by its full path: the library then finds it loaded.
	var module uintptr
	for _, name := range []string{runtimeLibrary, library} {
		path := filepath.Join(dir, name)
		if module, err = purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
			return nil, fmt.Errorf("load %s: %w", path, err)
		}
	}
	e := &engine{}
	var create func(config unsafe.Pointer) uintptr
	for name, target := range map[string]any{
		"SherpaOnnxCreateOfflineTts": &create, "SherpaOnnxOfflineTtsGenerateWithConfig": &e.generate,
		"SherpaOnnxDestroyOfflineTtsGeneratedAudio": &e.free, "SherpaOnnxDestroyOfflineTts": &e.destroy,
	} {
		symbol, err := purego.Dlsym(module, name)
		if err != nil {
			return nil, err
		}
		purego.RegisterFunc(target, symbol)
	}
	config, err := modelConfig(unix.BytePtrFromString)
	if err != nil {
		return nil, err
	}
	if e.handle = create(unsafe.Pointer(config)); e.handle == 0 {
		return nil, errors.New("the model of the voices does not load")
	}
	e.callback = purego.NewCallback(e.hear)
	return e, nil
}

// hear is called by the library with each piece that it has made.
func (e *engine) hear(samples *float32, n int32, _ float32, _ uintptr) int32 {
	if e.heard != nil && samples != nil && n > 0 {
		e.heard(slices.Clone(unsafe.Slice(samples, n)))
	}
	return 1
}

func (e *engine) close() { e.destroy(e.handle) }

// say gives the sound of a sentence to heard, piece by piece, in the voice of a
// recording.
func (e *engine) say(sentence string, voice sound, heard func([]float32)) error {
	text, err := unix.BytePtrFromString(sentence)
	if err != nil {
		return err
	}
	config, err := generation(voice, unix.BytePtrFromString)
	if err != nil {
		return err
	}
	e.heard = heard
	defer func() { e.heard = nil }()
	audio := e.generate(e.handle, text, unsafe.Pointer(config), e.callback, 0)
	if audio == 0 {
		return errors.New("no sound for this sentence")
	}
	e.free(audio)
	return nil
}
