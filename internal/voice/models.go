package voice

import (
	"os"
	"path/filepath"

	"tivilauncher/internal/config"
)

// The files of the two models that install-voice.ps1 knows.
const (
	fastModel     = "ggml-small-q8_0.bin"
	accurateModel = "ggml-large-v3-turbo-q5_0.bin"
)

// Models lists the choices that make a difference: none unless both models are
// installed.
func Models(dir string) []string {
	if has(dir, fastModel) && has(dir, accurateModel) {
		return []string{config.RecognitionAuto, config.RecognitionFast, config.RecognitionAccurate}
	}
	return nil
}

// modelFor is the file to use, empty for the only one that is there.
func modelFor(dir, wanted string, powerful bool) string {
	name := fastModel
	if wanted == config.RecognitionAccurate || wanted != config.RecognitionFast && powerful {
		name = accurateModel
	}
	if has(dir, name) {
		return name
	}
	return ""
}

func has(dir, name string) bool {
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}
