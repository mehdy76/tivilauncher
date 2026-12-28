package extras

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type member struct{ name, content, link string }

// served gives the content under this name on a server.
func servedFile(t *testing.T, name string, content []byte) Extra {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(content) }))
	t.Cleanup(server.Close)
	sum := sha256.Sum256(content)
	return Extra{Name: name, url: server.URL, size: int64(len(content)), hash: hex.EncodeToString(sum[:])}
}

func tarGz(t *testing.T, members ...member) []byte {
	var out bytes.Buffer
	compressed := gzip.NewWriter(&out)
	writer := tar.NewWriter(compressed)
	for _, m := range members {
		header := &tar.Header{Name: m.name, Mode: 0o755, Size: int64(len(m.content)), Typeflag: tar.TypeReg}
		if m.link != "" {
			header.Typeflag, header.Linkname, header.Size = tar.TypeSymlink, m.link, 0
		}
		if err := writer.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write([]byte(m.content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(writer.Close(), compressed.Close()); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestInstallVoice(t *testing.T) {
	to := filepath.Join(t.TempDir(), "whisper")
	if err := os.Mkdir(to, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ggml-old.bin", "kept.txt"} {
		if err := os.WriteFile(filepath.Join(to, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	engine := servedFile(t, "engine.tar.gz", tarGz(t,
		member{name: "bin/whisper-cli", content: "#!/bin/sh\nexit 0\n"},
		member{name: "bin/libwhisper.so.1.2", content: "library"},
		member{name: "bin/libwhisper.so.1", link: "libwhisper.so.1.2"},
		member{name: "bin/other", content: "not kept"},
	))
	model := servedFile(t, "ggml-new.bin", []byte("model"))
	run := func(engine Extra) error {
		return installVoice(context.Background(), http.DefaultClient, to, engine, []Extra{model})
	}
	if err := run(engine); err != nil {
		t.Fatal(err)
	}
	var got []string
	list, _ := os.ReadDir(to)
	for _, e := range list {
		got = append(got, e.Name())
	}
	const want = "INSTALLED ggml-new.bin kept.txt libwhisper.so.1 libwhisper.so.1.2 whisper-cli"
	if strings.Join(got, " ") != want {
		t.Errorf("%q, want %s", got, want)
	}
	if data, _ := os.ReadFile(filepath.Join(to, "libwhisper.so.1")); string(data) != "library" {
		t.Errorf("link: %q", data)
	}
	// Another run downloads nothing, even without a server; a change of release does.
	gone := engine
	gone.url = "http://127.0.0.1:1/"
	if err := run(gone); err != nil {
		t.Errorf("installed again: %v", err)
	}
	gone.hash = strings.Repeat("0", 64)
	if run(gone) == nil {
		t.Error("another release, and nothing done")
	}
	wrong := engine
	wrong.hash = gone.hash
	if run(wrong) == nil {
		t.Error("another file accepted")
	}
	if err := run(engine); err != nil {
		t.Errorf("after a failure: %v", err)
	}
	if _, err := os.Stat(to + ".new"); err == nil {
		t.Error("left its work")
	}
}

func TestInstallSpeech(t *testing.T) {
	work := t.TempDir()
	ready := filepath.Join(work, "ready")
	if err := os.Mkdir(ready, 0o700); err != nil {
		t.Fatal(err)
	}
	engine := servedFile(t, "engine.tar.gz", tarGz(t,
		member{name: "x/lib/libsherpa-onnx-c-api.so", content: "a"}, member{name: "x/lib/libonnxruntime.so", content: "b"}))
	model := servedFile(t, "model.tar.gz", tarGz(t,
		member{name: "pocket/vocab.json", content: "{}"}, member{name: "pocket/voices/estelle.wav", content: "RIFF"}))
	if err := prepareSpeech(context.Background(), http.DefaultClient, work, ready, engine, model); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"libsherpa-onnx-c-api.so", "libonnxruntime.so", "vocab.json", "voices/estelle.wav", "voices/canadienne-1.wav"} {
		if _, err := os.Stat(filepath.Join(ready, name)); err != nil {
			t.Error(err)
		}
	}
}

func TestArchiveStaysInItsFolder(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, members := range map[string][]member{
		"climbs":   {{name: "../evil", content: "x"}},
		"absolute": {{name: "/tmp/evil", content: "x"}},
		"link out": {{name: "out", link: outside}, {name: "out/evil", content: "x"}},
		"reads":    {{name: "take", link: filepath.Join(outside, "secret")}},
	} {
		dir := t.TempDir()
		archive := filepath.Join(dir, "a.tar.gz")
		if err := os.WriteFile(archive, tarGz(t, members...), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := take(archive, filepath.Join(dir, "all"), filepath.Join(dir, "ready"), func(n string) string { return n }); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if list, _ := os.ReadDir(outside); len(list) != 1 {
			t.Errorf("%s: written outside", name)
		}
	}
}

func TestNothingToDownload(t *testing.T) {
	if err := VacuumTube.Install(t.Context(), t.TempDir(), nil); !errors.Is(err, ErrUnavailable) {
		t.Errorf("err = %v", err)
	}
	t.Setenv("PATH", t.TempDir())
	if err := InstallEngine(t.Context(), t.TempDir(), nil); !errors.Is(err, ErrUnavailable) {
		t.Errorf("err = %v", err)
	}
	if EngineInstalled("") {
		t.Error("installed without mpv")
	}
}

// Trying again succeeds once the package is there.
func TestEngineInstalledLater(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if InstallEngine(t.Context(), "", nil) == nil {
		t.Error("installed without mpv")
	}
	mpv := filepath.Join(dir, "mpv")
	if err := os.WriteFile(mpv, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := InstallEngine(t.Context(), "", nil); err != nil || !EngineInstalled("") || EnginePath("") != mpv {
		t.Errorf("err = %v, path %s", err, EnginePath(""))
	}
}
