package voice

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

const (
	maxThreads = 6
	// The large model gains from more, if the cores are real ones.
	maxAccurateThreads = 12
	maxOutput          = 16 << 10
	// contextRate is how many positions of whisper's window one second takes.
	// The whole window, 30 s, is 1500: computing only what the sentence needs
	// halves the time.
	contextRate = 50
	minContext  = 768 // with 512, a word more in fifty is wrong, and the large model repeats itself
	maxContext  = 1500

	// beamSize is how many sentences are compared: 1 is a little faster, and wrong a
	// little more often.
	beamSize = "5"

	statusDLLNotFound = 0xC0000135
)

// prompts shows whisper the names and the orders to expect: without it, it
// writes "Montre le son" and "Géliphain". Only ASCII: the program reads its
// arguments in the code page of Windows, not in UTF-8.
var prompts = map[string]string{
	"fr": "Ouvre YouTube. Lance Jellyfin. Monte le son. Cherche sur Twitch.",
	"en": "Open YouTube. Launch Jellyfin. Turn up the volume. Search on Twitch.",
}

// whisper runs whisper-cli, which leaves no memory taken between two sentences.
type whisper struct {
	dir     string
	path    string // of the model, or empty for the one of dir
	threads int    // 0 for the usual number
}

func (w whisper) program() string { return filepath.Join(w.dir, "whisper-cli.exe") }

// model is the name of the first model, without its folder.
func (w whisper) model() string {
	if w.path != "" {
		return w.path
	}
	found, _ := filepath.Glob(filepath.Join(w.dir, "ggml-*.bin"))
	if len(found) == 0 {
		return ""
	}
	return filepath.Base(found[0])
}

func (w whisper) available() bool {
	if w.dir == "" || w.model() == "" {
		return false
	}
	for _, name := range []string{"whisper-cli.exe", "whisper.dll", "ggml.dll", "ggml-base.dll"} {
		if _, err := os.Stat(filepath.Join(w.dir, name)); err != nil {
			return false
		}
	}
	return true
}

func (w whisper) threadCount() int {
	if w.threads > 0 {
		return w.threads
	}
	if w.accurate() {
		return max(maxThreads, min(maxAccurateThreads, cores()))
	}
	return min(maxThreads, runtime.NumCPU())
}

func (w whisper) accurate() bool { return filepath.Base(w.model()) == accurateModel }

func languageOf(name string) string {
	if prompts[name] == "" {
		return "fr"
	}
	return name
}

// positions is how much of its window whisper computes for so many samples.
func positions(samples int) int {
	return max(minContext, min(maxContext, samples*contextRate/Rate+64))
}

func (w whisper) args(language, hint string, samples int) []string {
	return []string{
		"-m", w.model(), "-l", languageOf(language), "--prompt", hint,
		"-t", strconv.Itoa(w.threadCount()),
		"-ac", strconv.Itoa(positions(samples)),
		"-bs", beamSize, "-bo", "1",
		"-sns", "-nt", "-np",
		// Sound from the standard input; it then only prints the text if
		// asked for a text file, whose name is by default the output.
		"-otxt", "-f", "-",
	}
}

func (w whisper) transcribe(ctx context.Context, sound []int16, language, hint string) (string, error) {
	// The model is named from the working directory, for the code page as well.
	cmd := exec.CommandContext(ctx, w.program(), w.args(language, hint, len(sound))...)
	cmd.Dir = w.dir
	cmd.Stdin = bytes.NewReader(WAV(sound))
	out, problems := &bounded{}, &bounded{}
	cmd.Stdout, cmd.Stderr = out, problems
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && uint32(exit.ExitCode()) == statusDLLNotFound {
			return "", &Error{NotInstalled, errors.New("the Visual C++ runtime is missing")}
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("whisper: %w: %.300s", err, problems.data)
	}
	return string(out.data), nil
}

// bounded keeps the beginning of an output and ignores the rest.
type bounded struct{ data []byte }

func (b *bounded) Write(p []byte) (int, error) {
	b.data = append(b.data, p[:min(len(p), maxOutput-len(b.data))]...)
	return len(p), nil
}

// WAV is the sound as a WAV file, at least one second long: whisper refuses
// much shorter ones.
func WAV(sound []int16) []byte {
	samples := max(len(sound), Rate)
	size := samples * 2
	out := make([]byte, 0, 44+size)
	le := binary.LittleEndian
	out = append(out, "RIFF"...)
	out = le.AppendUint32(out, uint32(36+size))
	out = append(out, "WAVEfmt "...)
	out = le.AppendUint32(out, 16)
	out = le.AppendUint16(out, 1) // PCM
	out = le.AppendUint16(out, 1) // mono
	out = le.AppendUint32(out, Rate)
	out = le.AppendUint32(out, Rate*2)
	out = le.AppendUint16(out, 2)
	out = le.AppendUint16(out, 16)
	out = append(out, "data"...)
	out = le.AppendUint32(out, uint32(size))
	for _, v := range sound {
		out = le.AppendUint16(out, uint16(v))
	}
	return append(out, make([]byte, 2*(samples-len(sound)))...)
}
