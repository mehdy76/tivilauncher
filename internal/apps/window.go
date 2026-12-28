package apps

import (
	"fmt"
	"math"
)

const placeTolerance = 2 // pixels

// inPlace returns where a window goes on a screen: a corner is a third of its
// width, 5 % away from its edges.
func inPlace(screen rectangle, p Place) (rectangle, error) {
	w, h := screen.Right-screen.Left, screen.Bottom-screen.Top
	width := w / 3
	height := width * 9 / 16
	left, right := screen.Left+w/20, screen.Right-w/20-width
	top, bottom := screen.Top+h/20, screen.Bottom-h/20-height
	at := func(x, y int32) (rectangle, error) {
		return rectangle{Left: x, Top: y, Right: x + width, Bottom: y + height}, nil
	}
	switch p {
	case Full:
		return screen, nil
	case TopLeft:
		return at(left, top)
	case TopRight:
		return at(right, top)
	case BottomLeft:
		return at(left, bottom)
	case BottomRight:
		return at(right, bottom)
	}
	return rectangle{}, fmt.Errorf("unknown place %q", p)
}

func near(a, b rectangle) bool {
	for _, d := range []int32{a.Left - b.Left, a.Top - b.Top, a.Right - b.Right, a.Bottom - b.Bottom} {
		if max(d, -d) > placeTolerance {
			return false
		}
	}
	return true
}

// part rounds edges rather than sizes: neighbours touch.
func part(r rectangle, x, y, width, height float64) rectangle {
	w, h := float64(r.Right-r.Left), float64(r.Bottom-r.Top)
	at := func(from int32, v float64) int32 { return from + int32(math.Round(v)) }
	return rectangle{Left: at(r.Left, x*w), Top: at(r.Top, y*h), Right: at(r.Left, (x+width)*w), Bottom: at(r.Top, (y+height)*h)}
}

// Preview is the live picture of a window, in a rectangle given as fractions of
// the window that shows it.
type Preview struct {
	Source              uintptr
	X, Y, Width, Height float64
}

// fit centres a picture of the given size in its rectangle of a window, and
// keeps its shape.
func fit(p Preview, hostWidth, hostHeight, width, height int32) rectangle {
	x, y := p.X*float64(hostWidth), p.Y*float64(hostHeight)
	w, h := p.Width*float64(hostWidth), p.Height*float64(hostHeight)
	if width > 0 && height > 0 {
		scale := min(w/float64(width), h/float64(height))
		x += (w - scale*float64(width)) / 2
		y += (h - scale*float64(height)) / 2
		w, h = scale*float64(width), scale*float64(height)
	}
	round := func(v float64) int32 { return int32(math.Round(v)) }
	return rectangle{Left: round(x), Top: round(y), Right: round(x + w), Bottom: round(y + h)}
}
