package assistant

// ollamaPlaces are looked at when Ollama is not in the PATH: where its install
// script puts it.
func ollamaPlaces() []string {
	return []string{"/usr/local/bin/ollama", "/usr/bin/ollama"}
}
