package volumebar

import (
	"context"
	"fmt"
	"image"
	"math"
	"runtime"
	"strconv"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	stays = 1800 * time.Millisecond
	fades = 200 * time.Millisecond
	frame = 16 * time.Millisecond
	idle  = 50 * time.Millisecond // between two looks at the messages
)

const (
	wsPopup = 0x80000000
	// Over everything, seen by neither the mouse, the keyboard nor Alt+Tab.
	wsExOverlay = 0x00080000 | 0x00000020 | 0x00000008 | 0x08000000 | 0x00000080 // LAYERED, TRANSPARENT, TOPMOST, NOACTIVATE, TOOLWINDOW

	swShowNoActivate = 4
	swpKeep          = 0x0001 | 0x0002 | 0x0010 // NOSIZE, NOMOVE, NOACTIVATE
	hwndTopmost      = ^uintptr(0)
	metricWidth      = 0
	metricHeight     = 1
	pmRemove         = 1
	ulwAlpha         = 2
	sourceAlpha      = 1 << 24 // AC_SRC_ALPHA, in a BLENDFUNCTION

	fontWeight  = 600
	antialiased = 4
	transparent = 1
	white       = 0xFFFFFF
	textFormat  = 0x0002 | 0x0004 | 0x0020 // RIGHT, VCENTER, SINGLELINE
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	procRegister     = user32.NewProc("RegisterClassExW")
	procCreateWindow = user32.NewProc("CreateWindowExW")
	procDestroy      = user32.NewProc("DestroyWindow")
	procDefWindow    = user32.NewProc("DefWindowProcW")
	procShowWindow   = user32.NewProc("ShowWindow")
	procSetWindowPos = user32.NewProc("SetWindowPos")
	procGetMetrics   = user32.NewProc("GetSystemMetrics")
	procPeekMessage  = user32.NewProc("PeekMessageW")
	procDispatch     = user32.NewProc("DispatchMessageW")
	procUpdate       = user32.NewProc("UpdateLayeredWindow")
	procDrawText     = user32.NewProc("DrawTextW")

	gdi32          = windows.NewLazySystemDLL("gdi32.dll")
	procNewDC      = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC   = gdi32.NewProc("DeleteDC")
	procNewSection = gdi32.NewProc("CreateDIBSection")
	procSelect     = gdi32.NewProc("SelectObject")
	procDelete     = gdi32.NewProc("DeleteObject")
	procNewFont    = gdi32.NewProc("CreateFontW")
	procTextColour = gdi32.NewProc("SetTextColor")
	procBackground = gdi32.NewProc("SetBkMode")
	procFlush      = gdi32.NewProc("GdiFlush")
)

var className = sync.OnceValues(func() (*uint16, error) {
	name, err := windows.UTF16PtrFromString("TiviLauncherVolume")
	if err != nil {
		return nil, err
	}
	definition := struct {
		size, style                        uint32
		procedure                          uintptr
		classExtra, windowExtra            int32
		instance, icon, cursor, background uintptr
		menu, name                         *uint16
		smallIcon                          uintptr
	}{procedure: procDefWindow.Addr(), name: name}
	definition.size = uint32(unsafe.Sizeof(definition))
	if atom, _, err := procRegister.Call(uintptr(unsafe.Pointer(&definition))); atom == 0 {
		return nil, fmt.Errorf("RegisterClassEx: %w", err)
	}
	return name, nil
})

type state struct {
	look  Look
	level float32
	muted bool
}

// Bar is the picture of the volume. Nothing exists of it while it does not show.
type Bar struct {
	next chan state
	mu   sync.Mutex
	look Look
}

// New returns a bar that shows once Run is called.
func New() *Bar { return &Bar{next: make(chan state, 1), look: neutral} }

// SetLook changes how it looks from the next time on.
func (b *Bar) SetLook(look Look) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.look = look
}

// Show draws the volume, from 0 to 1, for a moment. Only one goroutine may call it.
func (b *Bar) Show(level float32, muted bool) {
	b.mu.Lock()
	look := b.look
	b.mu.Unlock()
	select {
	case <-b.next: // too late for that one
	default:
	}
	b.next <- state{look, level, muted}
}

// Run draws until ctx ends. It tells what fails, and goes on with the next change.
func (b *Bar) Run(ctx context.Context, failed func(error)) {
	runtime.LockOSThread() // windows belong to a thread
	defer runtime.UnlockOSThread()
	for {
		select {
		case <-ctx.Done():
			return
		case s := <-b.next:
			if err := b.session(ctx, s); err != nil {
				failed(err)
			}
		}
	}
}

// session keeps a window for as long as the volume changes, then a moment.
func (b *Bar) session(ctx context.Context, s state) error {
	w, err := open()
	if err != nil {
		return err
	}
	defer w.close()
	for {
		if err := w.paint(s); err != nil {
			return err
		}
		next, again, err := b.wait(ctx, w)
		if err != nil || !again {
			return err
		}
		s = next
	}
}

// wait reports whether the volume changed before the window was gone.
func (b *Bar) wait(ctx context.Context, w *window) (next state, again bool, err error) {
	since := time.Now()
	for {
		pause := idle
		left := stays + fades - time.Since(since)
		if left <= 0 {
			return state{}, false, nil
		}
		if left < fades {
			pause = frame
			if err := w.update(uint8(255 * left / fades)); err != nil {
				return state{}, false, err
			}
		}
		select {
		case <-ctx.Done():
			return state{}, false, nil
		case next := <-b.next:
			return next, true, nil
		case <-time.After(pause):
		}
		pump()
	}
}

// pump answers Windows, which waits for every window when it has news for all.
func pump() {
	var message struct {
		window     uintptr
		id         uint32
		wide, long uintptr
		time       uint32
		x, y       int32
		_          uint32
	}
	for {
		if got, _, _ := procPeekMessage.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0, pmRemove); got == 0 {
			return
		}
		_, _, _ = procDispatch.Call(uintptr(unsafe.Pointer(&message)))
	}
}

type window struct {
	handle        uintptr
	left, top     int32
	scale         float64
	width, height int
	canvas        *canvas
}

func open() (*window, error) {
	class, err := className()
	if err != nil {
		return nil, err
	}
	x, _, _ := procGetMetrics.Call(metricWidth)
	y, _, _ := procGetMetrics.Call(metricHeight)
	// Of the smaller side, for a screen that is not wide.
	scale := min(float64(y)/1080, float64(x)/1280)
	w := &window{scale: scale, width: int(math.Ceil(barWidth * scale)), height: int(math.Ceil(barHeight * scale))}
	w.left, w.top = int32((int(x)-w.width)/2), int32(top*scale)
	if w.canvas, err = newCanvas(w.width, w.height); err != nil {
		return nil, err
	}
	w.handle, _, err = procCreateWindow.Call(wsExOverlay, uintptr(unsafe.Pointer(class)), 0, wsPopup,
		uintptr(w.left), uintptr(w.top), uintptr(w.width), uintptr(w.height), 0, 0, 0, 0)
	if w.handle == 0 {
		w.canvas.close()
		return nil, fmt.Errorf("CreateWindowEx: %w", err)
	}
	return w, nil
}

func (w *window) close() {
	_, _, _ = procDestroy.Call(w.handle)
	w.canvas.close()
}

func (w *window) paint(s state) error {
	number, err := w.number(percent(s.level), s.look.Font)
	if err != nil {
		return err
	}
	picture := draw(s.look, s.level, s.muted, w.scale)
	colour := s.look.textColour(s.muted)
	for i, coverage := range number {
		if coverage > 0 {
			blend(picture, i%w.width, i/w.width, colour, float64(coverage)/255)
		}
	}
	w.canvas.put(picture)
	if err := w.update(255); err != nil {
		return err
	}
	// Above what came over the others since the last time.
	_, _, _ = procSetWindowPos.Call(w.handle, hwndTopmost, 0, 0, 0, 0, swpKeep)
	_, _, _ = procShowWindow.Call(w.handle, swShowNoActivate)
	return nil
}

// update shows the canvas, with an opacity.
func (w *window) update(opacity uint8) error {
	at, from := [2]int32{w.left, w.top}, [2]int32{}
	size := [2]int32{int32(w.width), int32(w.height)}
	blending := uint32(opacity)<<16 | sourceAlpha
	if ok, _, err := procUpdate.Call(w.handle, 0, uintptr(unsafe.Pointer(&at)), uintptr(unsafe.Pointer(&size)),
		w.canvas.dc, uintptr(unsafe.Pointer(&from)), 0, uintptr(unsafe.Pointer(&blending)), ulwAlpha); ok == 0 {
		return fmt.Errorf("UpdateLayeredWindow: %w", err)
	}
	return nil
}

// number writes it where it goes, and returns how much of each pixel it covers:
// Windows knows nothing of opacity when it writes.
func (w *window) number(value int, font string) ([]uint8, error) {
	text, err := windows.UTF16FromString(strconv.Itoa(value))
	if err != nil {
		return nil, err
	}
	face, err := windows.UTF16PtrFromString(font)
	if err != nil {
		return nil, err
	}
	height := int32(-textHeight * w.scale)
	handle, _, err := procNewFont.Call(uintptr(height), 0, 0, 0, fontWeight, 0, 0, 0, 0, 0, 0, antialiased, 0, uintptr(unsafe.Pointer(face)))
	if handle == 0 {
		return nil, fmt.Errorf("CreateFont: %w", err)
	}
	defer func() { _, _, _ = procDelete.Call(handle) }()
	dc := w.canvas.dc
	before, _, _ := procSelect.Call(dc, handle)
	defer func() { _, _, _ = procSelect.Call(dc, before) }()
	clear(w.canvas.pixels)
	_, _, _ = procTextColour.Call(dc, white)
	_, _, _ = procBackground.Call(dc, transparent)
	area := [4]int32{int32(textLeft * w.scale), 0, int32(textRight * w.scale), int32(w.height)}
	if ok, _, err := procDrawText.Call(dc, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)-1), uintptr(unsafe.Pointer(&area)), textFormat); ok == 0 {
		return nil, fmt.Errorf("DrawText: %w", err)
	}
	_, _, _ = procFlush.Call() // it may write later otherwise
	coverage := make([]uint8, w.width*w.height)
	for i := range coverage {
		coverage[i] = w.canvas.pixels[4*i]
	}
	return coverage, nil
}

// canvas is a picture that Windows and Go both write in: blue, green, red, opacity.
type canvas struct {
	dc, bitmap, before uintptr
	pixels             []uint8
}

func newCanvas(width, height int) (*canvas, error) {
	dc, _, err := procNewDC.Call(0)
	if dc == 0 {
		return nil, fmt.Errorf("CreateCompatibleDC: %w", err)
	}
	header := struct {
		size                       uint32
		width, height              int32
		planes, bits               uint16
		compression, bytes         uint32
		horizontal, vertical       int32
		coloursUsed, coloursNeeded uint32
	}{size: 40, width: int32(width), height: int32(-height), planes: 1, bits: 32} // from the top
	var pixels *uint8
	bitmap, _, err := procNewSection.Call(dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&pixels)), 0, 0)
	if bitmap == 0 {
		_, _, _ = procDeleteDC.Call(dc)
		return nil, fmt.Errorf("CreateDIBSection: %w", err)
	}
	before, _, _ := procSelect.Call(dc, bitmap)
	return &canvas{dc, bitmap, before, unsafe.Slice(pixels, 4*width*height)}, nil
}

func (c *canvas) put(picture *image.RGBA) {
	for i := 0; i < len(c.pixels); i += 4 {
		p := picture.Pix[i : i+4]
		c.pixels[i], c.pixels[i+1], c.pixels[i+2], c.pixels[i+3] = p[2], p[1], p[0], p[3]
	}
}

func (c *canvas) close() {
	_, _, _ = procSelect.Call(c.dc, c.before)
	_, _, _ = procDelete.Call(c.bitmap)
	_, _, _ = procDeleteDC.Call(c.dc)
}
