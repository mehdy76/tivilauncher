package speech

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var liveCorpus = flag.String("corpus", "", "phrases.tsv to say with every voice, for the measures of docs/voice.md")

// filmLines are the sound of a film, behind the one who speaks.
const filmLines = "Tu ne comprends pas, il est trop tard pour revenir en arrière. Elle est partie hier soir sans rien dire à personne. " +
	"Alors on fait quoi maintenant ? On attend que la police arrive, et on leur raconte toute l'histoire depuis le début."

// TestLiveCorpus writes 00-estelle.wav and the like to -out. Nothing is played.
func TestLiveCorpus(t *testing.T) {
	if *liveDir == "" || *liveCorpus == "" || *liveOut == "" {
		t.Skip("needs -live, -corpus and -out")
	}
	file, err := os.Open(*liveCorpus)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	texts := map[string]string{"film": filmLines}
	for lines := bufio.NewScanner(file); lines.Scan(); {
		if fields := strings.Split(lines.Text(), "\t"); len(fields) == 4 {
			said, _, _ := strings.Cut(fields[3], "|")
			texts[fmt.Sprintf("%02d", len(texts)-1)] = said
		}
	}
	t.Chdir(*liveDir)
	e, err := load()
	if err != nil {
		t.Fatal(err)
	}
	defer e.close()
	for _, name := range Available(".") {
		voice, err := readVoice(recording(name))
		if err != nil {
			t.Fatal(err)
		}
		for number, text := range texts {
			said := sound{rate: sampleRate}
			for _, sentence := range split(text, true) {
				if err := e.say(spoken(sentence), voice, func(samples []float32) { said.samples = append(said.samples, samples...) }); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(*liveOut, number+"-"+name+".wav"), wavFile(said), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	// The voice of Windows comes from another synthesiser: its mistakes are others.
	script := "Add-Type -AssemblyName System.Speech; $s = New-Object System.Speech.Synthesis.SpeechSynthesizer; $s.SelectVoice('Microsoft Hortense Desktop')\n"
	for number, text := range texts {
		path := filepath.Join(*liveOut, number+"-hortense.wav")
		script += fmt.Sprintf("$s.SetOutputToWaveFile('%s'); $s.Speak('%s')\n", quoted(path), quoted(text))
	}
	path := filepath.Join(t.TempDir(), "say.ps1")
	if err := os.WriteFile(path, []byte("\ufeff"+script+"$s.Dispose()\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.CommandContext(t.Context(), "powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", path).CombinedOutput(); err != nil {
		t.Errorf("no voice of Windows: %v: %.500s", err, out)
	}
}

func quoted(s string) string { return strings.ReplaceAll(s, "'", "''") }
