// Package speech reads the answers of the assistant aloud, with a model that runs
// on this PC: nothing is sent anywhere. A process of its own does it, for the
// home screen to survive the library, and for the memory to be given back.
package speech

import (
	"os"
	"path/filepath"
	"slices"
)

const (
	library      = "sherpa-onnx-c-api.dll"
	temperature  = 0.3 // advised by the model
	steps        = 5
	seed         = 1     // the same sentence is always said the same way
	sampleRate   = 24000 // of what the model says
	maxReference = 20    // seconds of a voice that are listened to
)

// files are what the model needs besides the voices.
var files = []string{
	library, "onnxruntime.dll", "lm_flow.int8.onnx", "lm_main.int8.onnx", "encoder.onnx", "decoder.onnx",
	"text_conditioner.onnx", "vocab.json", "token_scores.json",
}

// Folder is where the voices are, among the data of TiviLauncher.
const Folder = "speech"

// Off is the choice of those who only want to read.
const Off = "off"

// Voices are those that can be chosen, the default one first. Each is a
// recording, voices\<name>.wav, that the model imitates.
var Voices = []string{"estelle", "fabien", "canadienne-1", "canadienne-2"}

// Installed reports whether the answers can be read aloud.
func Installed(dir string) bool {
	return len(Available(dir)) > 0
}

// Available lists the voices that are installed, none without the model.
func Available(dir string) []string {
	exists := func(name string) bool {
		info, err := os.Stat(filepath.Join(dir, name))
		return err == nil && info.Mode().IsRegular()
	}
	for _, name := range files {
		if !exists(name) {
			return nil
		}
	}
	return slices.DeleteFunc(slices.Clone(Voices), func(voice string) bool { return !exists(recording(voice)) })
}

func recording(voice string) string { return filepath.Join("voices", voice+".wav") }

// Choose gives the voice to use for a setting: the default one when it is empty
// or unknown, Off when there is none or when it was asked for.
func Choose(available []string, setting string) string {
	switch {
	case setting == Off || len(available) == 0:
		return Off
	case slices.Contains(available, setting):
		return setting
	}
	return available[0]
}
