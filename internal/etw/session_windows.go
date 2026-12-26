// Package etw runs a real-time ETW session on a single provider, with control
// over buffer flushing. It binds only the six functions this needs.
package etw

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/qpc"
)

// BthPort is the Windows Bluetooth driver, whose events carry raw L2CAP frames.
var BthPort = windows.GUID{
	Data1: 0x8a1f9517, Data2: 0x3a8c, Data3: 0x4a9e,
	Data4: [8]byte{0xa0, 0x18, 0x4f, 0x17, 0xa2, 0x00, 0xf2, 0x77},
}

// ErrAccessDenied means the process may not control ETW sessions.
var ErrAccessDenied = errors.New("access denied: run elevated, or from an account in the Performance Log Users group")

const (
	wnodeFlagTracedGUID     = 0x00020000
	clientContextQPC        = 1
	realTimeMode            = 0x00000100
	noPerProcessorBuffering = 0x10000000

	processTraceRealTime     = 0x00000100
	processTraceRawTimestamp = 0x00001000
	processTraceEventRecord  = 0x10000000

	controlStop  = 1
	controlFlush = 3

	enableProvider = 1
	allKeywords    = ^uint64(0)
	allLevels      = 0xFF

	invalidTraceHandle = ^uint64(0)

	bufferKiB  = 64
	minBuffers = 8
	maxBuffers = 64
)

var (
	advapi32           = windows.NewLazySystemDLL("advapi32.dll")
	procStartTrace     = advapi32.NewProc("StartTraceW")
	procControlTrace   = advapi32.NewProc("ControlTraceW")
	procEnableTraceEx2 = advapi32.NewProc("EnableTraceEx2")
	procOpenTrace      = advapi32.NewProc("OpenTraceW")
	procProcessTrace   = advapi32.NewProc("ProcessTrace")
	procCloseTrace     = advapi32.NewProc("CloseTrace")
)

// Handler receives an event on the trace thread. payload is only valid during
// the call, and at is on the qpc clock.
type Handler func(payload []byte, at time.Duration)

// windows.NewCallback never frees its callbacks, so a single one is shared and
// finds its session through the record's UserContext.
var (
	recordCallback = sync.OnceValue(func() uintptr { return windows.NewCallback(onRecord) })
	sessions       sync.Map // uintptr -> *Session
	lastSessionID  atomic.Uintptr
)

// Session is a running trace.
type Session struct {
	name     *uint16
	provider windows.GUID
	handler  Handler
	id       uintptr
	handle   uint64
	trace    uint64

	stopOnce sync.Once
	stopErr  error
	stopping chan struct{}
	flusher  sync.WaitGroup
	done     chan struct{}
	err      error // set before done is closed
	panics   atomic.Uint64
}

// Start replaces any session left over under the same name, then delivers the
// provider's events to handler, flushing buffers every flushInterval. Without
// that flush, ETW holds events back for at least a second.
func Start(name string, provider windows.GUID, flushInterval time.Duration, handler Handler) (*Session, error) {
	if flushInterval <= 0 {
		return nil, fmt.Errorf("flush interval must be positive, got %v", flushInterval)
	}
	name16, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	s := &Session{
		name:     name16,
		provider: provider,
		handler:  handler,
		id:       lastSessionID.Add(1),
		stopping: make(chan struct{}),
		done:     make(chan struct{}),
	}

	if err := StopByName(name); err != nil {
		return nil, err
	}
	if err := s.start(); err != nil {
		return nil, describe("StartTrace", err)
	}
	if err := s.enable(); err != nil {
		return nil, errors.Join(describe("EnableTraceEx2", err), s.control(controlStop))
	}
	sessions.Store(s.id, s)
	if err := s.open(); err != nil {
		sessions.Delete(s.id)
		return nil, errors.Join(describe("OpenTrace", err), s.control(controlStop))
	}

	go s.process()
	s.flusher.Add(1)
	go s.flushLoop(flushInterval)
	return s, nil
}

// StopByName ends a session left behind by a killed process, if there is one.
func StopByName(name string) error {
	name16, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	orphan := &Session{name: name16}
	if err := orphan.control(controlStop); err != nil && !errors.Is(err, windows.ERROR_WMI_INSTANCE_NOT_FOUND) {
		return describe("stop the previous session", err)
	}
	return nil
}

// Done is closed when the trace ends, whether through Stop or on its own.
func (s *Session) Done() <-chan struct{} { return s.done }

// Err returns why the trace ended. Call it after Done is closed.
func (s *Session) Err() error { return s.err }

// Panics counts events whose handler panicked.
func (s *Session) Panics() uint64 { return s.panics.Load() }

// Stop ends the session and waits for the last events to be delivered.
func (s *Session) Stop() error {
	s.stopOnce.Do(func() {
		close(s.stopping)
		s.flusher.Wait()
		if err := s.control(controlStop); err != nil && !errors.Is(err, windows.ERROR_WMI_INSTANCE_NOT_FOUND) {
			s.stopErr = describe("stop", err)
			// The session survives, so only closing the consumer can end ProcessTrace.
			_, _, _ = procCloseTrace.Call(uintptr(s.trace))
		}
	})
	<-s.done
	return s.stopErr
}

func newProperties() *sessionProperties {
	p := &sessionProperties{}
	p.Wnode.BufferSize = uint32(unsafe.Sizeof(*p))
	p.Wnode.Flags = wnodeFlagTracedGUID
	p.LoggerNameOffset = uint32(unsafe.Offsetof(p.loggerName))
	p.LogFileNameOffset = uint32(unsafe.Offsetof(p.logFileName))
	return p
}

func (s *Session) start() error {
	p := newProperties()
	p.Wnode.ClientContext = clientContextQPC
	p.BufferSize = bufferKiB
	p.MinimumBuffers = minBuffers
	p.MaximumBuffers = maxBuffers
	// One shared buffer rather than one per CPU keeps the frequent flushes cheap.
	p.LogFileMode = realTimeMode | noPerProcessorBuffering
	p.LogFileNameOffset = 0
	p.FlushTimer = 1
	r, _, _ := procStartTrace.Call(
		uintptr(unsafe.Pointer(&s.handle)),
		uintptr(unsafe.Pointer(s.name)),
		uintptr(unsafe.Pointer(p)))
	return status(r)
}

func (s *Session) enable() error {
	r, _, _ := procEnableTraceEx2.Call(
		uintptr(s.handle),
		uintptr(unsafe.Pointer(&s.provider)),
		enableProvider, allLevels,
		uintptr(allKeywords), 0,
		0, 0)
	return status(r)
}

func (s *Session) open() error {
	logfile := &eventTraceLogfile{
		LoggerName:          s.name,
		ProcessTraceMode:    processTraceRealTime | processTraceEventRecord | processTraceRawTimestamp,
		EventRecordCallback: recordCallback(),
		Context:             s.id,
	}
	r, _, callErr := procOpenTrace.Call(uintptr(unsafe.Pointer(logfile)))
	if uint64(r) == invalidTraceHandle {
		return callErr
	}
	s.trace = uint64(r)
	return nil
}

// control addresses the session by name, so it also reaches an orphan.
func (s *Session) control(code uintptr) error {
	p := newProperties()
	r, _, _ := procControlTrace.Call(0, uintptr(unsafe.Pointer(s.name)), uintptr(unsafe.Pointer(p)), code)
	return status(r)
}

func (s *Session) process() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	r, _, _ := procProcessTrace.Call(uintptr(unsafe.Pointer(&s.trace)), 1, 0, 0)
	select {
	case <-s.stopping:
		r = 0 // asked for; Windows gives various errors when it was still connecting
	default:
	}
	s.err = status(r)
	_, _, _ = procCloseTrace.Call(uintptr(s.trace))
	sessions.Delete(s.id)
	close(s.done)
}

func (s *Session) flushLoop(interval time.Duration) {
	defer s.flusher.Done()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopping:
			return
		case <-s.done:
			return
		case <-ticker.C:
			// A failed flush only costs latency; a dead session closes done.
			_ = s.control(controlFlush)
		}
	}
}

func onRecord(record *eventRecord) uintptr {
	value, ok := sessions.Load(record.UserContext)
	if !ok {
		return 0
	}
	s := value.(*Session)
	// A panic must not unwind through the native frames of ProcessTrace.
	defer func() {
		if recover() != nil {
			s.panics.Add(1)
		}
	}()
	if record.ProviderID != s.provider || record.UserDataLength == 0 || record.UserData == nil {
		return 0
	}
	s.handler(unsafe.Slice((*byte)(record.UserData), int(record.UserDataLength)), qpc.FromTicks(record.TimeStamp))
	return 0
}

func status(r uintptr) error {
	if r == 0 {
		return nil
	}
	return windows.Errno(r)
}

func describe(action string, err error) error {
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return fmt.Errorf("%s: %w", action, ErrAccessDenied)
	}
	return fmt.Errorf("%s: %w", action, err)
}
