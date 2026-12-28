package extras

import (
	"archive/tar"
	"compress/bzip2"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"tivilauncher/internal/speech"
	"tivilauncher/internal/voice"
	"tivilauncher/tools"
)

// The downloads of install-voice.ps1 and install-speech.ps1, with the builds of
// the same releases for Linux, on a 64-bit PC. The sizes and hashes of the
// programs are those that GitHub gives for them; the models are the same files.
var (
	whisperEngine = Extra{
		Name: "whisper-bin-ubuntu-x64.tar.gz",
		url:  "https://github.com/ggml-org/whisper.cpp/releases/download/b5907/whisper-bin-ubuntu-x64.tar.gz",
		size: 10413708,
		hash: "a6199027fe5b4239c84171d2bca4c0ff44ec86a515494d5a39b237b212d429bd",
	}
	fastModel = Extra{
		Name: "ggml-small-q8_0.bin",
		url:  "https://huggingface.co/ggerganov/whisper.cpp/resolve/5359861c739e955e79d9a303bcbc70fb988958b1/ggml-small-q8_0.bin",
		size: 264464607,
		hash: "49c8fb02b65e6049d5fa6c04f81f53b867b5ec9540406812c643f177317f779f",
	}
	accurateModel = Extra{
		Name: "ggml-large-v3-turbo-q5_0.bin",
		url:  "https://huggingface.co/ggerganov/whisper.cpp/resolve/5359861c739e955e79d9a303bcbc70fb988958b1/ggml-large-v3-turbo-q5_0.bin",
		size: 574041195,
		hash: "394221709cd5ad1f40c46e6031ca61bce88931e6e088c188294c6d5a55ffa7e2",
	}
	speechEngine = Extra{
		Name: "sherpa-onnx-v2.0.4-linux-x64-shared-lib.tar.bz2",
		url:  "https://github.com/k2-fsa/sherpa-onnx/releases/download/v2.0.4/sherpa-onnx-v2.0.4-linux-x64-shared-lib.tar.bz2",
		size: 10803890,
		hash: "aa6c181dc00285bb56ad0c9d7dcce77e536d44e265f96cb87da29cc8761ab242",
	}
	speechModel = Extra{
		Name: "pocket-french-int8.tar.bz2",
		url:  "https://huggingface.co/Duf-1/pocket-tts-sherpa-onnx/resolve/d92afeb9a95280981a81ab4af17f5fd665312419/pocket-french-int8.tar.bz2",
		size: 85977560,
		hash: "e8ade9d1043dfec6e5d0e85770171cf5363d2def53196e9c19dbb1624095f9ef",
	}
)

// whisperFiles are the programs and libraries that are kept of whisper.cpp.
var whisperFiles = regexp.MustCompile(`^(whisper-(cli|server)|lib(whisper|ggml)[A-Za-z0-9_-]*\.so(\.[0-9]+)*)$`)

// unpacked is more than any of the archives holds.
const unpacked = 1 << 30

// VoiceRuntimeMissing reports whether VoiceRuntime has to be installed: never
// here.
func VoiceRuntimeMissing() bool { return false }

// InstallVoice installs the speech recognition into to, for the current account.
// What is already there is not downloaded again.
func InstallVoice(ctx context.Context, to string) error {
	models := []Extra{fastModel}
	if voice.Powerful() {
		models = append(models, accurateModel)
	}
	return installVoice(ctx, newHTTPClient(), to, whisperEngine, models)
}

func installVoice(ctx context.Context, client *http.Client, to string, engine Extra, models []Extra) error {
	present := func() bool {
		if !voice.Installed(to) {
			return false
		}
		for _, model := range models {
			if info, err := os.Stat(filepath.Join(to, model.Name)); err != nil || info.Size() != model.size {
				return false
			}
		}
		return true
	}
	return install(ctx, to, stamp(append([]Extra{engine}, models...)), present, func(ctx context.Context, work, ready string) error {
		return prepareVoice(ctx, client, work, ready, engine, models)
	}, replaceVoice)
}

// InstallSpeech installs the voices of the assistant in the same way.
func InstallSpeech(ctx context.Context, to string) error {
	return installSpeech(ctx, newHTTPClient(), to, speechEngine, speechModel)
}

func installSpeech(ctx context.Context, client *http.Client, to string, engine, model Extra) error {
	return install(ctx, to, stamp([]Extra{engine, model}), func() bool { return speech.Installed(to) }, func(ctx context.Context, work, ready string) error {
		return prepareSpeech(ctx, client, work, ready, engine, model)
	}, func(ready, to string) error {
		// Nothing else is ever put there.
		if err := os.RemoveAll(to); err != nil {
			return err
		}
		return os.Rename(ready, to)
	})
}

// installedFile holds what was installed, for another run to have nothing to do.
const installedFile = "INSTALLED"

// stamp names the downloads by their content: another release is another stamp.
func stamp(downloads []Extra) string {
	var out strings.Builder
	for _, e := range downloads {
		out.WriteString(e.hash + "\n")
	}
	return out.String()
}

// install lets fill make a folder next to to, for the files to be moved at the
// end instead of copied, then place puts it there. Everything is checked before.
// An install that was cut short starts over. Nothing is done when to holds these
// downloads and present finds their files.
func install(ctx context.Context, to, stamp string, present func() bool,
	fill func(ctx context.Context, work, ready string) error, place func(ready, to string) error) (err error) {
	if runtime.GOARCH != "amd64" {
		return ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	work := filepath.Clean(to) + ".new"
	ready := filepath.Join(work, "ready")
	if err := os.RemoveAll(work); err != nil {
		return err
	}
	marker := filepath.Join(to, installedFile)
	if data, err := os.ReadFile(marker); err == nil && string(data) == stamp && present() {
		return nil
	}
	if err := os.MkdirAll(ready, 0o700); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(work)) }()
	if err := fill(ctx, work, ready); err != nil {
		return err
	}
	// The stamp goes first and comes back last: a move cut short is not an install.
	if err := os.Remove(marker); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := place(ready, to); err != nil {
		return err
	}
	return os.WriteFile(marker, []byte(stamp), 0o600)
}

func (e Extra) into(ctx context.Context, client *http.Client, folder string) (string, error) {
	file := filepath.Join(folder, e.Name)
	if err := e.download(ctx, client, file, nil); err != nil {
		return "", fmt.Errorf("download %s: %w", e.Name, err)
	}
	return file, nil
}

func prepareVoice(ctx context.Context, client *http.Client, work, ready string, engine Extra, models []Extra) error {
	archive, err := engine.into(ctx, client, work)
	if err != nil {
		return err
	}
	for _, model := range models {
		file, err := model.into(ctx, client, ready)
		if err != nil {
			return err
		}
		if err := os.Chmod(file, 0o600); err != nil {
			return err
		}
	}
	// Libraries often come with links to them: each name becomes a file.
	err = take(archive, filepath.Join(work, "engine"), ready, func(name string) string {
		if base := path.Base(name); whisperFiles.MatchString(base) {
			return base
		}
		return ""
	})
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, filepath.Join(ready, "whisper-cli"), "--version")
	cmd.Env = append(os.Environ(), "LD_LIBRARY_PATH="+ready)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("whisper-cli does not start here: %w: %.300s", err, out)
	}
	return nil
}

// replaceVoice moves the new files in. Another model left there could be used
// instead of them.
func replaceVoice(ready, to string) error {
	if err := os.MkdirAll(to, 0o700); err != nil {
		return err
	}
	old, err := os.ReadDir(to)
	if err != nil {
		return err
	}
	for _, entry := range old {
		name := entry.Name()
		if !entry.IsDir() && (whisperFiles.MatchString(name) || strings.HasPrefix(name, "ggml") && strings.HasSuffix(name, ".bin")) {
			if err := os.Remove(filepath.Join(to, name)); err != nil {
				return err
			}
		}
	}
	fresh, err := os.ReadDir(ready)
	if err != nil {
		return err
	}
	for _, entry := range fresh {
		if err := os.Rename(filepath.Join(ready, entry.Name()), filepath.Join(to, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

func prepareSpeech(ctx context.Context, client *http.Client, work, ready string, engine, model Extra) error {
	libraries, err := engine.into(ctx, client, work)
	if err != nil {
		return err
	}
	archive, err := model.into(ctx, client, work)
	if err != nil {
		return err
	}
	found := 0
	err = take(libraries, filepath.Join(work, "engine"), ready, func(name string) string {
		switch base := path.Base(name); base {
		case "libsherpa-onnx-c-api.so", "libonnxruntime.so":
			found++
			return base
		}
		return ""
	})
	if err != nil {
		return err
	}
	if found != 2 {
		return errors.New("the archive of sherpa-onnx lacks a library")
	}
	// The model is in a folder of its own, which is left out.
	err = take(archive, filepath.Join(work, "model"), ready, func(name string) string {
		_, rest, _ := strings.Cut(name, "/")
		return rest
	})
	if err != nil {
		return err
	}
	// The voices of TiviLauncher, see tools/voices/README.md.
	voices, err := fs.Glob(tools.Speech, "voices/*.wav")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(ready, "voices"), 0o700); err != nil {
		return err
	}
	for _, name := range voices {
		data, err := tools.Speech.ReadFile(name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(ready, filepath.FromSlash(name)), data, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// take unpacks a tar.gz or tar.bz2 into the folder all, then copies to the folder
// ready each file that named gives a name. Neither a name nor a link may lead out
// of all.
func take(archive, all, ready string, named func(string) string) (err error) {
	if err := os.Mkdir(all, 0o700); err != nil {
		return err
	}
	root, err := os.OpenRoot(all)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := untar(archive, root); err != nil {
		return fmt.Errorf("unpack %s: %w", filepath.Base(archive), err)
	}
	return fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		to := named(name)
		if to == "" {
			return nil
		}
		if !filepath.IsLocal(to) {
			return errors.New("unexpected name in the archive")
		}
		info, err := root.Stat(name) // of what a link leads to
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		from, err := root.Open(name)
		if err != nil {
			return err
		}
		defer from.Close()
		target := filepath.Join(ready, filepath.FromSlash(to))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm()&0o700|0o600)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, from)
		return errors.Join(err, out.Close())
	})
}

func untar(archive string, root *os.Root) error {
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	var plain io.Reader
	if strings.HasSuffix(archive, ".bz2") {
		plain = bzip2.NewReader(file)
	} else if plain, err = gzip.NewReader(file); err != nil {
		return err
	}
	reader := tar.NewReader(io.LimitReader(plain, unpacked))
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		name := path.Clean(header.Name)
		if !filepath.IsLocal(name) {
			return errors.New("unexpected name in the archive")
		}
		if err := root.MkdirAll(path.Dir(name), 0o700); err != nil {
			return err
		}
		switch header.Typeflag {
		case tar.TypeDir:
			err = root.MkdirAll(name, 0o700)
		case tar.TypeSymlink:
			err = root.Symlink(header.Linkname, name)
		case tar.TypeReg:
			var out *os.File
			if out, err = root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, header.FileInfo().Mode().Perm()&0o700|0o600); err == nil {
				_, err = io.Copy(out, io.LimitReader(reader, unpacked))
				err = errors.Join(err, out.Close())
			}
		}
		if err != nil {
			return err
		}
	}
}
