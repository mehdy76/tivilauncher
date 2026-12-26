package speech

import (
	"bufio"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestMain is also the process that a Reader starts: it writes what it should say.
func TestMain(m *testing.M) {
	path := os.Getenv("SPEECH_TEST_OUT")
	if path == "" {
		os.Exit(m.Run())
	}
	said := ""
	for lines := bufio.NewScanner(os.Stdin); lines.Scan(); {
		said += lines.Text() + "|"
	}
	if err := os.WriteFile(path, []byte(said), 0o600); err != nil {
		os.Exit(1)
	}
}

func TestReader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "said")
	t.Setenv("SPEECH_TEST_OUT", path)
	r := Start(slog.New(slog.DiscardHandler), os.Args[0])
	r.Follow("Je cherche ce film. Un")
	r.Follow("") // it found it, and starts over
	r.Follow("Il dure 90 min. Il date")
	r.Follow("Il dure 90 min. Il date de 1997. Bon")
	r.End("Il dure 90 min. Il date de 1997. Bon film")
	r.End("Too late. Really too late.")
	const want = "Je cherche ce film.|Il dure quatre-vingt-dix minutes.|Il date de mille neuf cent quatre-vingt-dix-sept.|Bon film.|"
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if got, err := os.ReadFile(path); err == nil && string(got) == want {
			break
		} else if time.Now().After(deadline) {
			t.Fatalf("said %q, %v", got, err)
		}
	}
	r.Stop()
}

func TestStopReader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "said")
	t.Setenv("SPEECH_TEST_OUT", path)
	r := Start(slog.New(slog.DiscardHandler), os.Args[0])
	r.Follow("Une phrase assez longue. Et")
	r.Stop()
	time.Sleep(300 * time.Millisecond)
	if _, err := os.Stat(path); err == nil {
		t.Error("the process went on")
	}
	r.End("Une phrase assez longue. Et la fin.")
	Start(slog.New(slog.DiscardHandler), "no such program").End("Rien.")
}
