package voice

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	loadMax   = 40 * time.Second // reading a large model from a slow disk
	loadProbe = 25 * time.Millisecond
)

// server keeps whisper-server running with the model in memory, from the press of
// the button until some time after the last sentence. The model is read while the
// user speaks. Its requests are in UTF-8, unlike the arguments of whisper-cli.
type server struct {
	whisper
	idle time.Duration
	http *http.Client
	more map[string]string // parameters to try, for TestLiveMeasure

	mu    sync.Mutex
	run   *running
	using int // sentences being transcribed
	timer *time.Timer
}

// running is a process of whisper-server.
type running struct {
	address string
	ended   chan struct{} // closed once the process is gone
	stop    func()
}

func newServer(w whisper, idle time.Duration) *server {
	return &server{whisper: w, idle: idle, http: &http.Client{Transport: &http.Transport{Proxy: nil}}}
}

func (s *server) program() string { return filepath.Join(s.dir, "whisper-server.exe") }

// available tells whether the program is there: older installations lack it.
func (s *server) available() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := os.Stat(s.program())
	return err == nil
}

// use changes the model: the process that has another one ends.
func (s *server) use(w whisper) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.whisper != w {
		s.whisper = w
		s.halt()
	}
}

// warm starts the process unless it runs, and lets it end by itself later.
func (s *server) warm() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.ready()
	return err
}

// ready gives the process, started if needed. The lock is held.
func (s *server) ready() (*running, error) {
	if s.run != nil {
		select {
		case <-s.run.ended:
			s.run = nil
		default:
		}
	}
	if s.run == nil {
		run, err := s.start()
		if err != nil {
			return nil, err
		}
		s.run = run
	}
	s.rest()
	return s.run, nil
}

// rest ends the process after the idle time. The lock is held.
func (s *server) rest() {
	if s.timer != nil {
		s.timer.Stop()
	}
	s.timer = time.AfterFunc(s.idle, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.using == 0 {
			s.halt()
		}
	})
}

func (s *server) halt() {
	if s.run != nil {
		s.run.stop()
		s.run = nil
	}
}

func (s *server) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.timer != nil {
		s.timer.Stop()
	}
	s.halt()
}

func (s *server) start() (*running, error) {
	// A port that is free now. Should another program take it meanwhile, the
	// process ends, or the secret path below gives an error.
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	path := "/" + rand.Text() // no page of a browser can guess it

	cmd := exec.Command(s.program(), "-m", s.model(), "-t", strconv.Itoa(s.threadCount()),
		"--host", "127.0.0.1", "--port", strconv.Itoa(port), "--request-path", path, "-nt", "-sns")
	cmd.Dir = s.dir
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	// The process ends with this one, even after a crash.
	job, err := lastingAsLongAs(cmd.Process.Pid)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, err
	}
	r := &running{address: fmt.Sprintf("http://127.0.0.1:%d%s", port, path), ended: make(chan struct{})}
	r.stop = func() { _ = cmd.Process.Kill() }
	go func() {
		_ = cmd.Wait()
		_ = windows.CloseHandle(job)
		close(r.ended)
	}()
	return r, nil
}

// lastingAsLongAs puts a process in a job that Windows ends with this program.
func lastingAsLongAs(pid int) (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	if err == nil {
		var process windows.Handle
		if process, err = windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid)); err == nil {
			err = windows.AssignProcessToJobObject(job, process)
			_ = windows.CloseHandle(process)
		}
	}
	if err != nil {
		_ = windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

func (s *server) transcribe(ctx context.Context, sound []int16, language, hint string) (string, error) {
	s.mu.Lock()
	run, err := s.ready()
	if err != nil {
		s.mu.Unlock()
		return "", err
	}
	s.using++
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.using--
		s.rest()
		s.mu.Unlock()
	}()
	if err := s.loaded(ctx, run); err != nil {
		return "", err
	}
	fields := map[string]string{
		"language": languageOf(language), "prompt": hint, "response_format": "json",
		"audio_ctx": strconv.Itoa(positions(len(sound))),
		"beam_size": beamSize, "best_of": "1",
	}
	for name, value := range s.more {
		fields[name] = value
	}
	return s.ask(ctx, run, sound, fields)
}

// loaded waits until the model is read: the process only listens afterwards.
func (s *server) loaded(ctx context.Context, run *running) error {
	ctx, cancel := context.WithTimeout(ctx, loadMax)
	defer cancel()
	for {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, run.address+"/health", nil)
		if err != nil {
			return err
		}
		if response, err := s.http.Do(request); err == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-run.ended:
			return errors.New("whisper-server ended")
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(loadProbe):
		}
	}
}

func (s *server) ask(ctx context.Context, run *running, sound []int16, fields map[string]string) (string, error) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for name, value := range fields {
		_ = form.WriteField(name, value) // a buffer takes everything
	}
	file, _ := form.CreateFormFile("file", "a.wav")
	_, _ = file.Write(WAV(sound))
	_ = form.Close()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, run.address+"/inference", &body)
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", form.FormDataContentType())
	response, err := s.http.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, maxOutput))
	if err != nil {
		return "", err
	}
	var answer struct{ Text, Error string }
	if err := json.Unmarshal(data, &answer); err != nil || response.StatusCode != http.StatusOK || answer.Error != "" {
		return "", fmt.Errorf("whisper-server: status %d: %.200s", response.StatusCode, answer.Error)
	}
	return answer.Text, nil
}
