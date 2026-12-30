// Command tivilauncher-miracast receives the screen of an Android phone or of a Windows PC,
// with the receiver of Windows. The launcher keeps it running while the option is on; its
// window only shows while a device sends its screen. It says what happens on its standard
// output, with the lines of internal/cast. See docs/cast.md. It must not be elevated.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"sync"
	"time"

	"tivilauncher/internal/cast"
	"tivilauncher/internal/winrt"
)

const (
	statusPoll = 5 * time.Second
	// deafAfter is for how many looks in a row Windows may not listen: it stops for a
	// moment between two devices.
	deafAfter = 4
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "tivilauncher-miracast:", err)
		os.Exit(1)
	}
}

func run() error {
	name := flag.String("name", "TiviLauncher", "what the devices show")
	forget := flag.Bool("forget", false, "ask every device for a code again")
	open := flag.Bool("open", false, "let every device in without a code")
	try := flag.String("try", "", "show this video, by its address, instead of receiving anything: for development")
	flag.Parse()
	if err := errors.Join(winrt.Load(), winrt.KeepRuntime()); err != nil {
		return err
	}
	w, err := openWindow()
	if err != nil {
		return err
	}
	if *try != "" {
		return showFile(w, *try)
	}
	return winrt.InApartment(func() error {
		s, reason, err := listen(*name, *forget, *open, events{
			code:  func(code string) { say(cast.State{Status: cast.Asking, Code: code}) },
			media: func(source *winrt.Object) error { return start(w, source) },
			gone:  func() { stop(w) },
		})
		if err != nil {
			say(cast.State{Status: cast.Failed, Reason: reason})
			return err
		}
		defer s.close()
		w.closed = s.disconnect
		return follow(s)
	})
}

// follow says when devices can see the TV. It returns once they cannot any more: the
// launcher starts this program again, less and less often.
func follow(s *session) error {
	listening := false
	for deaf := 0; ; time.Sleep(statusPoll) {
		reason, err := s.trouble()
		switch {
		case err != nil:
			return err
		case reason == "":
			if deaf = 0; !listening {
				listening = true
				say(cast.State{Status: cast.Waiting})
			}
		default:
			if deaf++; deaf >= deafAfter {
				say(cast.State{Status: cast.Failed, Reason: reason})
				return errors.New("no device can see this PC: " + reason)
			}
		}
	}
}

func start(w *window, source *winrt.Object) error {
	if err := w.show(source); err != nil {
		return err
	}
	say(cast.State{Status: cast.Showing})
	return nil
}

func stop(w *window) {
	w.hide()
	say(cast.State{Status: cast.Waiting})
}

var saying sync.Mutex

func say(s cast.State) {
	saying.Lock()
	defer saying.Unlock()
	fmt.Println(cast.Line(s))
}

func showFile(w *window, address string) error {
	over := make(chan struct{})
	var once sync.Once
	w.closed = func() { once.Do(func() { close(over) }) }
	return winrt.InApartment(func() error {
		source, err := sourceOf(address)
		if err != nil {
			return err
		}
		defer source.Release()
		if err := start(w, source); err != nil {
			return err
		}
		<-over
		return nil
	})
}
