package assistant

import (
	"os"
	"path/filepath"
)

// ollamaPlaces are looked at when Ollama is not in the PATH: its installer adds it
// there, which running programs do not see.
func ollamaPlaces() []string {
	return []string{filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Ollama", "ollama.exe")}
}
