// Package rawinput reads the remote as an ordinary program can once the
// xiaomi-remote-filter driver presents it as a consumer control.
package rawinput

import (
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	usagePageConsumer = 0x0C
	usageControl      = 0x01
	usagePageDesktop  = 0x01
	usageKeyboard     = 0x06
	inputSink         = 0x00000100 // also when another window is in front
	remove            = 0x00000001

	inputData  = 0x10000003 // RID_INPUT
	deviceName = 0x20000007 // RIDI_DEVICENAME
	typeHID    = 2

	headerSize    = 24
	reportsOffset = headerSize + 8

	wmQuit     = 0x0012
	wmInput    = 0x00FF
	pmNoRemove = 0

	failed = ^uint32(0)
)

// remoteID is in the path of the remote. Multimedia keyboards share its usage.
const remoteID = "VID&012717_PID&32B2"

var (
	user32            = windows.NewLazySystemDLL("user32.dll")
	procRegister      = user32.NewProc("RegisterRawInputDevices")
	procData          = user32.NewProc("GetRawInputData")
	procDeviceInfo    = user32.NewProc("GetRawInputDeviceInfoW")
	procCreateWindow  = user32.NewProc("CreateWindowExW")
	procDestroyWindow = user32.NewProc("DestroyWindow")
	procGetMessage    = user32.NewProc("GetMessageW")
	procPeekMessage   = user32.NewProc("PeekMessageW")
	procDispatch      = user32.NewProc("DispatchMessageW")
	procPostThread    = user32.NewProc("PostThreadMessageW")
)

type device struct {
	usagePage, usage uint16
	flags            uint32
	target           uintptr
}

type message struct {
	hwnd    uintptr
	id      uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	x, y    int32
	private uint32
}

// Listener receives the reports of the remote. Windows keeps one registration
// per process and per kind of device, so there must be one Listener of each at a time.
type Listener struct {
	page     uint16
	usage    uint16
	receive  func(input uintptr)
	threadID uint32
	done     chan struct{}
	err      error // set before done is closed
	stopOnce sync.Once
}

// Start calls handler, on a thread of its own, with each report of the remote.
// The report is only valid during the call. The remote may be absent or asleep.
func Start(handler func(report []byte)) (*Listener, error) {
	return start(usagePageConsumer, usageControl, func(input uintptr) { receive(input, handler) })
}

func start(page, usage uint16, receive func(input uintptr)) (*Listener, error) {
	l := &Listener{page: page, usage: usage, receive: receive, done: make(chan struct{})}
	ready := make(chan error, 1)
	go l.run(ready)
	if err := <-ready; err != nil {
		<-l.done
		return nil, err
	}
	return l, nil
}

// Done is closed when the listener ends, whether through Stop or on its own.
func (l *Listener) Done() <-chan struct{} { return l.done }

// Err returns why the listener ended. Call it after Done is closed.
func (l *Listener) Err() error { return l.err }

// Stop waits for the last call of the handler.
func (l *Listener) Stop() error {
	l.stopOnce.Do(func() {
		_, _, _ = procPostThread.Call(uintptr(l.threadID), wmQuit, 0, 0)
	})
	<-l.done
	return nil
}

func (l *Listener) run(ready chan<- error) {
	// Never unlocked: a late WM_QUIT must not reach a thread that Go would reuse.
	runtime.LockOSThread()
	defer close(l.done)

	l.threadID = windows.GetCurrentThreadId()
	var msg message
	// Creates the message queue, so that Stop can post to it right away.
	_, _, _ = procPeekMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, pmNoRemove)

	// WM_INPUT is posted, so the loop below sees it: any class of window will do.
	class := windows.StringToUTF16Ptr("STATIC")
	const messageOnly = ^uintptr(2) // HWND_MESSAGE
	window, _, err := procCreateWindow.Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, messageOnly, 0, 0, 0)
	if window == 0 {
		ready <- fmt.Errorf("CreateWindowEx: %w", err)
		return
	}
	defer func() { _, _, _ = procDestroyWindow.Call(window) }()
	if err := l.register(inputSink, window); err != nil {
		ready <- err
		return
	}
	defer func() { _ = l.register(remove, 0) }()
	ready <- nil

	for {
		// 0 is WM_QUIT, -1 an error.
		r, _, err := procGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) < 0 {
			l.err = fmt.Errorf("GetMessage: %w", err)
		}
		if int32(r) <= 0 {
			return
		}
		if msg.id == wmInput {
			l.receive(msg.lParam)
		}
		_, _, _ = procDispatch.Call(uintptr(unsafe.Pointer(&msg))) // Windows frees the input there
	}
}

func (l *Listener) register(flags uint32, target uintptr) error {
	d := device{l.page, l.usage, flags, target}
	if ok, _, err := procRegister.Call(uintptr(unsafe.Pointer(&d)), 1, unsafe.Sizeof(d)); ok == 0 {
		return fmt.Errorf("RegisterRawInputDevices: %w", err)
	}
	return nil
}

func receive(input uintptr, handler func(report []byte)) {
	data, err := read(input)
	if err != nil {
		return // the device is gone
	}
	source, reports := split(data)
	if len(reports) == 0 || !isRemote(pathOf(source)) {
		return
	}
	for _, report := range reports {
		handler(report)
	}
}

func read(input uintptr) ([]byte, error) {
	var size uint32
	if r, _, err := procData.Call(input, inputData, 0, uintptr(unsafe.Pointer(&size)), headerSize); uint32(r) == failed {
		return nil, err
	}
	if size == 0 {
		return nil, errors.New("empty input")
	}
	data := make([]byte, size)
	r, _, err := procData.Call(input, inputData, uintptr(unsafe.Pointer(&data[0])), uintptr(unsafe.Pointer(&size)), headerSize)
	if uint32(r) == failed {
		return nil, err
	}
	return data[:min(int(uint32(r)), len(data))], nil
}

// split returns the device and the reports of a RAWINPUT structure, none if it
// does not come from a HID device or is not whole.
func split(data []byte) (source uintptr, reports [][]byte) {
	if len(data) < reportsOffset || binary.LittleEndian.Uint32(data) != typeHID {
		return 0, nil
	}
	source = uintptr(binary.LittleEndian.Uint64(data[8:]))
	size := uint64(binary.LittleEndian.Uint32(data[headerSize:]))
	count := uint64(binary.LittleEndian.Uint32(data[headerSize+4:]))
	data = data[reportsOffset:]
	if size == 0 || count > uint64(len(data))/size {
		return source, nil
	}
	for i := range count {
		reports = append(reports, data[i*size:(i+1)*size])
	}
	return source, reports
}

func pathOf(source uintptr) string {
	var size uint32 // in characters
	if r, _, _ := procDeviceInfo.Call(source, deviceName, 0, uintptr(unsafe.Pointer(&size))); uint32(r) == failed || size == 0 {
		return ""
	}
	name := make([]uint16, size)
	r, _, _ := procDeviceInfo.Call(source, deviceName, uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&size)))
	if uint32(r) == failed {
		return ""
	}
	return windows.UTF16ToString(name)
}

func isRemote(path string) bool { return strings.Contains(strings.ToUpper(path), remoteID) }
