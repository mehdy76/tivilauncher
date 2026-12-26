package apps

import (
	"math"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	thumbnailDestination = 0x01 // DWM_TNP_RECTDESTINATION
	thumbnailVisible     = 0x08 // DWM_TNP_VISIBLE
)

var (
	dwmapi                  = windows.NewLazySystemDLL("dwmapi.dll")
	procRegisterThumbnail   = dwmapi.NewProc("DwmRegisterThumbnail")
	procUpdateThumbnail     = dwmapi.NewProc("DwmUpdateThumbnailProperties")
	procUnregisterThumbnail = dwmapi.NewProc("DwmUnregisterThumbnail")
	procThumbnailSize       = dwmapi.NewProc("DwmQueryThumbnailSourceSize")
	procGetClientRect       = user32.NewProc("GetClientRect")
)

// thumbnailProperties is DWM_THUMBNAIL_PROPERTIES, which is packed: hence the
// arrays.
type thumbnailProperties struct {
	flags               uint32
	destination, source windows.Rect
	opacity             byte
	visible             [4]byte // BOOL
	clientAreaOnly      [4]byte // BOOL
}

// Preview is the live picture of a window, in a rectangle given as fractions of
// the window that shows it.
type Preview struct {
	Source              uintptr
	X, Y, Width, Height float64
}

// Previews are live pictures that Windows draws over a window of this program.
// Its methods are safe for concurrent use.
type Previews struct {
	host func() uintptr

	mu     sync.Mutex
	drawn  uintptr             // the window that thumbs belong to
	thumbs map[uintptr]uintptr // by source
}

// NewPreviews draws in the window that host returns, 0 while there is none.
func NewPreviews(host func() uintptr) *Previews {
	return &Previews{host: host, thumbs: make(map[uintptr]uintptr)}
}

// Show replaces the pictures shown. A window that has gone is left out.
func (p *Previews) Show(list []Preview) {
	host := p.host()
	p.mu.Lock()
	defer p.mu.Unlock()
	if host != p.drawn {
		p.keep(nil)
		p.drawn = host
	}
	shown := make(map[uintptr]bool)
	if host != 0 {
		for _, preview := range list {
			shown[preview.Source] = p.show(preview)
		}
	}
	p.keep(shown)
}

// Clear removes all the pictures.
func (p *Previews) Clear() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.keep(nil)
}

func (p *Previews) keep(shown map[uintptr]bool) {
	for source, thumb := range p.thumbs {
		if !shown[source] {
			_, _, _ = procUnregisterThumbnail.Call(thumb)
			delete(p.thumbs, source)
		}
	}
}

func (p *Previews) show(preview Preview) bool {
	thumb, known := p.thumbs[preview.Source]
	if !known {
		if r, _, _ := procRegisterThumbnail.Call(p.drawn, preview.Source, uintptr(unsafe.Pointer(&thumb))); int32(r) < 0 {
			return false
		}
		p.thumbs[preview.Source] = thumb
	}
	var client windows.Rect
	if ok, _, _ := procGetClientRect.Call(p.drawn, uintptr(unsafe.Pointer(&client))); ok == 0 {
		return false
	}
	var size struct{ width, height int32 }
	if r, _, _ := procThumbnailSize.Call(thumb, uintptr(unsafe.Pointer(&size))); int32(r) < 0 {
		return false
	}
	properties := thumbnailProperties{
		flags:       thumbnailDestination | thumbnailVisible,
		destination: fit(preview, client.Right, client.Bottom, size.width, size.height),
		visible:     [4]byte{1},
	}
	r, _, _ := procUpdateThumbnail.Call(thumb, uintptr(unsafe.Pointer(&properties)))
	return int32(r) >= 0
}

// fit centres a picture of the given size in its rectangle of a window, and
// keeps its shape.
func fit(p Preview, hostWidth, hostHeight, width, height int32) windows.Rect {
	x, y := p.X*float64(hostWidth), p.Y*float64(hostHeight)
	w, h := p.Width*float64(hostWidth), p.Height*float64(hostHeight)
	if width > 0 && height > 0 {
		scale := min(w/float64(width), h/float64(height))
		x += (w - scale*float64(width)) / 2
		y += (h - scale*float64(height)) / 2
		w, h = scale*float64(width), scale*float64(height)
	}
	round := func(v float64) int32 { return int32(math.Round(v)) }
	return windows.Rect{Left: round(x), Top: round(y), Right: round(x + w), Bottom: round(y + h)}
}
