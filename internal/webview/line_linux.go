package webview

import "sync"

// line is a queue without an end: what fills it never waits for what empties it.
type line[T any] struct {
	mu     sync.Mutex
	more   sync.Cond
	list   []T
	closed bool
}

func newLine[T any]() *line[T] {
	l := &line[T]{}
	l.more.L = &l.mu
	return l
}

func (l *line[T]) add(one T) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.closed {
		l.list = append(l.list, one)
		l.more.Signal()
	}
}

// close lets run end once it has done the rest.
func (l *line[T]) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closed = true
	l.more.Signal()
}

func (l *line[T]) run(do func(T)) {
	for {
		l.mu.Lock()
		for len(l.list) == 0 && !l.closed {
			l.more.Wait()
		}
		list := l.list
		l.list = nil
		l.mu.Unlock()
		if len(list) == 0 {
			return
		}
		for _, one := range list {
			do(one)
		}
	}
}
