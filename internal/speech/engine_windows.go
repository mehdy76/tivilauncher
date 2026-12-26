package speech

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

// maxThreads leaves processors to the model of the assistant.
const maxThreads = 4

// The structures of c-api.h, sherpa-onnx 2.0.4, for a 64-bit processor. Only the
// model in use is filled in.
type (
	cModel struct { // SherpaOnnxOfflineTtsModelConfig
		vits        [7]uintptr // four paths, three floats, one path
		threads     int32
		debug       int32
		provider    *byte
		matcha      [7]uintptr
		kokoro      [8]uintptr
		kitten      [6]uintptr
		zipvoice    [8]uintptr
		pocket      cPocket
		supertonic  [7]uintptr
		ruleFsts    *byte // from here, SherpaOnnxOfflineTtsConfig
		sentences   int32
		ruleFars    *byte
		silenceRate float32
	}
	cPocket struct {
		flow, main, encoder, decoder, conditioner, vocabulary, scores *byte

		cache int32
	}
	cGeneration struct {
		silenceRate   float32
		speed         float32
		speaker       int32
		reference     *float32
		referenceLen  int32
		referenceRate int32
		referenceText *byte
		steps         int32
		extra         *byte
		// Phonemes and tokens, which this model does not take. Longer than what
		// the library reads, for lack of a size to give it.
		rest [16]uintptr
	}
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
	var bad error
	text := func(s string) *byte {
		p, err := windows.BytePtrFromString(s)
		bad = errors.Join(bad, err)
		return p
	}
	config := &cModel{
		threads: int32(min(maxThreads, runtime.NumCPU())), provider: text("cpu"), sentences: 1, silenceRate: 1,
		pocket: cPocket{
			flow: text("lm_flow.int8.onnx"), main: text("lm_main.int8.onnx"), encoder: text("encoder.onnx"),
			decoder: text("decoder.onnx"), conditioner: text("text_conditioner.onnx"),
			vocabulary: text("vocab.json"), scores: text("token_scores.json"), cache: 2,
		},
	}
	if bad != nil {
		return nil, bad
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
	if len(voice.samples) == 0 {
		return errors.New("an empty voice")
	}
	options, err := json.Marshal(map[string]any{"temperature": temperature, "seed": seed, "max_reference_audio_len": maxReference})
	if err != nil {
		return err
	}
	extra, err := windows.BytePtrFromString(string(options))
	if err != nil {
		return err
	}
	config := &cGeneration{
		silenceRate: 1, speed: 1, steps: steps, extra: extra,
		reference: &voice.samples[0], referenceLen: int32(len(voice.samples)), referenceRate: int32(voice.rate),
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
