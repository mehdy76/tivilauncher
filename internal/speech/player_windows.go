package speech

import (
	"fmt"
	"runtime"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	winmm          = windows.NewLazySystemDLL("winmm.dll")
	waveOutOpen    = winmm.NewProc("waveOutOpen")
	waveOutPrepare = winmm.NewProc("waveOutPrepareHeader")
	waveOutWrite   = winmm.NewProc("waveOutWrite")
	waveOutUnprep  = winmm.NewProc("waveOutUnprepareHeader")
	waveOutPause   = winmm.NewProc("waveOutPause")
	waveOutRestart = winmm.NewProc("waveOutRestart")
	waveOutClose   = winmm.NewProc("waveOutClose")
)

const (
	waveMapper = 0xFFFFFFFF // the default output of Windows
	waveDone   = 1
	playedTick = 50 * time.Millisecond // between two looks at what was played
	// ahead is what must be ready before a sentence starts, for a slow PC not to
	// stop in the middle of a word.
	ahead = sampleRate * 3 / 2
)

type waveFormat struct {
	tag, channels   uint16
	rate, bytesRate uint32
	align, bits     uint16
	size            uint16
}

type waveHeader struct {
	data     *byte
	length   uint32
	recorded uint32
	user     uintptr
	flags    uint32
	loops    uint32
	next     uintptr
	reserved uintptr
}

// player plays pieces of sound one after the other. It serves one goroutine.
type player struct {
	handle  uintptr
	queue   []*waveHeader
	pin     runtime.Pinner // Windows reads the queue meanwhile
	waiting int            // samples that wait for more to come
	paused  bool
}

func openPlayer() (*player, error) {
	p := &player{}
	format := waveFormat{tag: 1, channels: 1, rate: sampleRate, bytesRate: 2 * sampleRate, align: 2, bits: 16}
	if code, _, _ := waveOutOpen.Call(uintptr(unsafe.Pointer(&p.handle)), waveMapper, uintptr(unsafe.Pointer(&format)), 0, 0, 0); code != 0 {
		return nil, fmt.Errorf("waveOutOpen: error %d", code)
	}
	return p, nil
}

func (p *player) add(samples []float32) error {
	if len(samples) == 0 {
		return nil
	}
	if p.idle() && !p.paused {
		_, _, _ = waveOutPause.Call(p.handle)
		p.paused, p.waiting = true, 0
	}
	data := sound{samples: samples}.pcm()
	h := &waveHeader{data: &data[0], length: uint32(len(data))}
	p.pin.Pin(h)
	p.pin.Pin(h.data)
	for _, call := range []*windows.LazyProc{waveOutPrepare, waveOutWrite} {
		if code, _, _ := call.Call(p.handle, uintptr(unsafe.Pointer(h)), unsafe.Sizeof(*h)); code != 0 {
			return fmt.Errorf("%s: error %d", call.Name, code)
		}
	}
	p.queue = append(p.queue, h)
	if p.waiting += len(samples); p.waiting >= ahead {
		p.start()
	}
	return nil
}

// start plays what waits, for lack of more to come.
func (p *player) start() {
	if p.paused {
		_, _, _ = waveOutRestart.Call(p.handle)
		p.paused = false
	}
}

func (p *player) idle() bool {
	for _, h := range p.queue {
		if atomic.LoadUint32(&h.flags)&waveDone == 0 {
			return false
		}
	}
	return true
}

// finish waits for the end of the sound.
func (p *player) finish() {
	p.start()
	for !p.idle() {
		time.Sleep(playedTick)
	}
	for _, h := range p.queue {
		_, _, _ = waveOutUnprep.Call(p.handle, uintptr(unsafe.Pointer(h)), unsafe.Sizeof(*h))
	}
	_, _, _ = waveOutClose.Call(p.handle)
	p.pin.Unpin()
}
