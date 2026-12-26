package remotemic

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	voiceService = "ab5e0001-5a21-4f05-bc7d-af01f617b664"
	toRemote     = "ab5e0002-5a21-4f05-bc7d-af01f617b664"
	fromAudio    = "ab5e0003-5a21-4f05-bc7d-af01f617b664"
	fromControl  = "ab5e0004-5a21-4f05-bc7d-af01f617b664"

	openTime = 2 * time.Second // Windows waits far longer for a device asleep
)

// gattLink is a link through Windows.
type gattLink struct {
	device  windows.Handle
	command characteristic
	audio   characteristic
	control characteristic
	event   windows.Handle
	id      uintptr
	queue   chan packet
}

// Windows calls back with a number, not a Go pointer. There is a single
// callback, as Go never frees one.
var (
	linksMu    sync.Mutex
	links      = map[uintptr]*gattLink{}
	lastLink   uintptr
	onChanged  = sync.OnceValue(func() uintptr { return windows.NewCallback(changed) })
	errTooLong = errors.New("the remote does not connect in time")
)

func changed(_ uintptr, event *changedEvent, id uintptr) uintptr {
	linksMu.Lock()
	l := links[id]
	linksMu.Unlock()
	if l == nil || event == nil || event.value == nil {
		return 0
	}
	p := packet{}
	switch event.handle {
	case l.audio.handle, l.audio.valueHandle:
		p.audio = true
	case l.control.handle, l.control.valueHandle:
	default:
		return 0
	}
	size := min(int(event.value.size), maxFrame)
	p.data = append([]byte(nil), unsafe.Slice(&event.value.data[0], size)...)
	select {
	case l.queue <- p:
	default: // never make Windows wait
	}
	return 0
}

// openLink finds the voice service, the one of a Xiaomi remote first.
func openLink(ctx context.Context) (link, error) {
	paths, err := servicePaths()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrAbsent, err)
	}
	path := ""
	for _, p := range paths {
		if strings.Contains(strings.ToLower(p), "{"+voiceService+"}") && (path == "" || isXiaomi(p)) {
			path = p
		}
	}
	if path == "" {
		return nil, ErrAbsent
	}
	type result struct {
		link *gattLink
		err  error
	}
	done := make(chan result)
	ctx, cancel := context.WithTimeoutCause(ctx, openTime, errTooLong)
	defer cancel()
	go func() {
		l, err := connect(path)
		select {
		case done <- result{l, err}:
		case <-ctx.Done():
			if err == nil {
				l.close()
			}
		}
	}()
	select {
	case r := <-done:
		if r.err != nil {
			return nil, r.err
		}
		return r.link, nil
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
}

func connect(path string) (l *gattLink, err error) {
	device, err := openPath(path, windows.GENERIC_READ|windows.GENERIC_WRITE)
	if err != nil {
		return nil, fmt.Errorf("open the voice service: %w", err)
	}
	l = &gattLink{device: device, queue: make(chan packet, 512)}
	defer func() {
		if err != nil {
			l.close()
		}
	}()
	if err := l.find(); err != nil {
		return nil, err
	}

	linksMu.Lock()
	lastLink++
	l.id = lastLink
	links[l.id] = l
	linksMu.Unlock()
	// Listen before asking to send, or the first messages are lost.
	wanted := registration{count: 2, characteristics: [2]characteristic{l.control, l.audio}}
	r, _, _ := procRegisterEvent.Call(uintptr(device), valueChanged, uintptr(unsafe.Pointer(&wanted)),
		onChanged(), l.id, uintptr(unsafe.Pointer(&l.event)), 0)
	if err := check("BluetoothGATTRegisterEvent", r); err != nil {
		return nil, err
	}
	for _, c := range []*characteristic{&l.control, &l.audio} {
		if err := subscribe(device, c, true); err != nil {
			return nil, err
		}
	}
	return l, nil
}

func (l *gattLink) find() error {
	all, err := services(l.device)
	if err != nil {
		return err
	}
	found := 0
	for i := range all {
		if all[i].id.String() != voiceService {
			continue
		}
		list, err := characteristics(l.device, &all[i])
		if err != nil {
			return err
		}
		for _, c := range list {
			switch c.id.String() {
			case toRemote:
				l.command = c
			case fromAudio:
				l.audio = c
			case fromControl:
				l.control = c
			default:
				continue
			}
			found++
		}
		break
	}
	if found != 3 {
		return fmt.Errorf("the voice service has %d of its 3 characteristics", found)
	}
	return nil
}

func (l *gattLink) packets() <-chan packet { return l.queue }

// write sends one command of the voice protocol, the only thing ever written
// besides the subscriptions.
func (l *gattLink) write(data []byte) error {
	var v value
	if len(data) > len(v.data) {
		return errors.New("command too long")
	}
	v.size = uint32(copy(v.data[:], data))
	flags := uintptr(0)
	if l.command.writeWithoutResponse != 0 {
		flags = writeWithoutResponse
	}
	r, _, _ := procSetValue.Call(uintptr(l.device), uintptr(unsafe.Pointer(&l.command)), uintptr(unsafe.Pointer(&v)), 0, flags)
	return check("BluetoothGATTSetCharacteristicValue", r)
}

// close leaves the remote as it was: subscribed to nothing.
func (l *gattLink) close() {
	if l.event != 0 {
		_ = subscribe(l.device, &l.audio, false)
		_ = subscribe(l.device, &l.control, false)
		_, _, _ = procUnregisterEvent.Call(uintptr(l.event), 0)
	}
	linksMu.Lock()
	delete(links, l.id)
	linksMu.Unlock()
	_ = windows.CloseHandle(l.device)
}
