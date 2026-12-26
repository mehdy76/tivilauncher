package speech

import (
	"context"
	"io"
	"log/slog"
	"os/exec"
	"sync"
	"syscall"

	"golang.org/x/sys/windows"
)

// maxPending is more than an answer has of sentences.
const maxPending = 200

// Reader reads one answer aloud, as it is written. Its methods return at once,
// and can be called from any goroutine.
type Reader struct {
	stop context.CancelFunc
	done <-chan struct{}

	mu    sync.Mutex
	said  int // sentences of the text
	lines chan string
	ended bool
}

// Start starts the process that speaks, given by its program and arguments: it
// must call Read. Doing it before the answer comes gives it the time to load.
func Start(log *slog.Logger, program string, args ...string) *Reader {
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, program, args...)
	// Below what the user looks at: a video may start meanwhile.
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW | windows.BELOW_NORMAL_PRIORITY_CLASS}
	problems := &tail{}
	cmd.Stderr = problems
	r := &Reader{stop: cancel, done: ctx.Done(), lines: make(chan string, maxPending)}
	in, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		cancel()
		log.Error("cannot read the answer aloud", "error", err)
		return r
	}
	go r.feed(ctx, in)
	go func() {
		defer cancel()
		if err := cmd.Wait(); err != nil && ctx.Err() == nil {
			log.Error("cannot read the answer aloud", "error", err, "output", string(problems.data))
		}
	}()
	return r
}

func (r *Reader) feed(ctx context.Context, in io.WriteCloser) {
	defer in.Close()
	for {
		select {
		case <-ctx.Done():
			return
		case line, more := <-r.lines:
			if !more {
				return
			}
			if _, err := io.WriteString(in, line+"\n"); err != nil {
				return
			}
		}
	}
}

// Follow gives the text so far, which replaces the previous one. Only whole
// sentences are said.
func (r *Reader) Follow(text string) { r.follow(text, false) }

// End gives the whole text. The voice goes on until its end.
func (r *Reader) End(text string) { r.follow(text, true) }

func (r *Reader) follow(text string, whole bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended {
		return
	}
	if text == "" { // the assistant starts over, after a search
		r.said = 0
	}
	sentences := split(text, whole)
	for ; r.said < len(sentences); r.said++ {
		select {
		case r.lines <- spoken(sentences[r.said]):
		default: // the process is stuck
		}
	}
	if whole {
		r.ended = true
		close(r.lines)
	}
}

// Done is closed when the voice has ended.
func (r *Reader) Done() <-chan struct{} { return r.done }

// Stop ends the voice at once.
func (r *Reader) Stop() { r.stop() }

// tail keeps the last words of a process.
type tail struct{ data []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.data = append(t.data, p...)
	t.data = t.data[max(0, len(t.data)-500):]
	return len(p), nil
}
