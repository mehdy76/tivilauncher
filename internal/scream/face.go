package scream

import (
	"image"
	"math"
	"runtime"
	"sync"
	"time"
)

type colour [3]float64

func (c colour) times(k float64) colour { return colour{c[0] * k, c[1] * k, c[2] * k} }

func mix(a, b colour, part float64) colour {
	part = min(1, max(0, part))
	for i := range a {
		a[i] += (b[i] - a[i]) * part
	}
	return a
}

// smooth goes from 0 to 1 between two values.
func smooth(from, to, x float64) float64 {
	x = min(1, max(0, (x-from)/(to-from)))
	return x * x * (3 - 2*x)
}

// oval is the distance to the centre of an ellipse, 1 on its edge.
func oval(x, y, cx, cy, rx, ry float64) float64 { return math.Hypot((x-cx)/rx, (y-cy)/ry) }

// grain is a noise without corners, between 0 and 1.
func grain(x, y float64) float64 {
	at := func(x, y float64) float64 {
		v := math.Sin(x*127.1+y*311.7) * 43758.5453
		return v - math.Floor(v)
	}
	i, j := math.Floor(x), math.Floor(y)
	u, v := smooth(0, 1, x-i), smooth(0, 1, y-j)
	above := at(i, j) + (at(i+1, j)-at(i, j))*u
	below := at(i, j+1) + (at(i+1, j+1)-at(i, j+1))*u
	return above + (below-above)*v
}

var (
	night = colour{10, 4, 16}
	skin  = colour{150, 72, 168}
	sick  = colour{226, 128, 92}
	bone  = colour{226, 208, 164}
	gum   = colour{150, 24, 52}
	pit   = colour{22, 2, 12}
	lick  = colour{44, 176, 176}
)

// eye is one of the three, and none is like another.
type eye struct{ x, y, size, pupil float64 }

var eyes = []eye{{-0.34, -0.3, 0.215, 0.22}, {0.33, -0.22, 0.15, 0.42}, {0.06, -0.62, 0.105, 0.3}}

const (
	mouthX, mouthY = 0.02, 0.4
	mouthW, mouthH = 0.5, 0.36
)

// paint is the colour of the face at a place, from -1 to 1 both ways.
func paint(x, y float64) colour {
	c := night
	// The horns go behind the head.
	for _, side := range []float64{-1, 1} {
		up := (-0.5 - y) / 0.48 // 0 at the root, 1 at the tip
		if up > -0.3 && up < 1 {
			middle := side * (0.42 + 0.3*math.Sin(1.9*up)) // it goes on inside the head
			wide := 0.13 * (1 - max(0, up))
			if off := (x - middle) / wide; math.Abs(off) < 1 {
				rings := 0.8 + 0.2*math.Sin(up*42+off)
				c = bone.times(rings * (0.35 + 0.6*math.Sqrt(1-off*off)))
			}
		}
	}
	// The head is narrow at the top, and all jaw below.
	width := 0.66 + 0.1*math.Sin(3*y+0.4) + 0.025*math.Sin(13*y)
	d := oval(x, y, 0, 0.04, width, 0.88)
	if d >= 1 {
		return c
	}
	height := math.Sqrt(1 - d*d)
	rough := grain(x*9, y*9)*0.6 + grain(x*26+7, y*26)*0.4
	c = mix(skin, sick, smooth(0.5, 0.8, grain(x*3.2+5, y*3.2+1)))
	// The light comes from below.
	c = c.times((0.28 + 0.75*height + 0.22*y) * (0.62 + 0.6*rough))
	// Wrinkles between the eyes, and two slits for a nose.
	if fold := oval(x, y, 0, -0.34, 0.16, 0.2); fold < 1 {
		c = c.times(1 - 0.45*(1-fold)*(0.5+0.5*math.Sin(70*y+9*math.Abs(x))))
	}
	for _, side := range []float64{-1, 1} {
		c = mix(c, pit, 1-smooth(0.7, 1.1, oval(x, y-side*x*0.5, side*0.075, -0.06, 0.028, 0.075)))
	}
	for _, e := range eyes {
		c = e.paint(c, x, y)
	}
	return mouth(c, x, y)
}

func (e eye) paint(c colour, x, y float64) colour {
	d := oval(x, y, e.x, e.y, e.size, e.size)
	c = c.times(0.25 + 0.75*smooth(1, 1.6, d)) // it is sunken
	if d >= 1 {
		return c
	}
	angle := math.Atan2(y-e.y, x-e.x)
	white := colour{238, 226, 176}
	vein := math.Abs(math.Sin(angle*6.5 + 1.8*grain(d*7, angle*2)))
	white = mix(white, colour{190, 20, 30}, (1-smooth(0.02, 0.16, vein))*smooth(0.45, 0.9, d))
	white = white.times(0.45 + 0.6*math.Sqrt(1-d*d))
	iris := mix(colour{255, 150, 10}, colour{170, 30, 10}, smooth(e.pupil, e.pupil*2, d)+0.3*math.Sin(angle*23))
	white = mix(iris, white, smooth(e.pupil*1.9, e.pupil*2.1, d))
	white = mix(colour{6, 2, 6}, white, smooth(e.pupil*0.9, e.pupil*1.05, d))
	shine := oval(x, y, e.x-0.3*e.size, e.y-0.35*e.size, 0.16*e.size, 0.12*e.size)
	return mix(colour{255, 255, 255}, white, smooth(0.7, 1.1, shine))
}

func mouth(c colour, x, y float64) colour {
	// Wider at the bottom, with a lip that is not straight.
	d := oval(x+0.05*math.Sin(9*y), y, mouthX, mouthY, mouthW*(0.85+0.3*(y-mouthY)), mouthH)
	c = mix(gum.times(0.55+0.5*grain(x*20, y*20)), c, smooth(1.07, 1.14, d))
	if d >= 1.03 {
		return c
	}
	c = mix(pit, gum, smooth(0.55, 1.05, d)*0.8)
	if tongue := oval(x-0.06*math.Sin(8*y), y, mouthX, mouthY+0.24, 0.2, 0.21); tongue < 1 {
		groove := 0.6 + 0.4*smooth(0, 0.03, math.Abs(x-mouthX-0.06*math.Sin(8*y)))
		c = lick.times((0.3 + 0.65*math.Sqrt(1-tongue*tongue)) * groove * (0.8 + 0.3*grain(x*50, y*50)))
	}
	// Teeth from both sides, each with its own length.
	across := (x - mouthX) / mouthW
	for _, row := range []struct{ count, side, long float64 }{{9, -1, 0.24}, {7, 1, 0.19}} {
		place := (across + 1) / 2 * row.count
		which := math.Floor(place)
		off := 2*(place-which) - 1
		long := row.long * (0.5 + 0.9*grain(which*3.7+row.side, 4.5))
		gumline := mouthY + row.side*mouthH*math.Sqrt(max(0, 1-across*across))
		in := (gumline - y) * row.side / long // 0 at the gum, 1 at the tip
		if in > -0.3 && in < 1 && math.Abs(off) < 0.92*(1-max(0, in)) {
			stain := mix(bone, colour{120, 84, 30}, 0.7*(1-smooth(0, 0.45, in)))
			c = stain.times(0.55 + 0.5*math.Sqrt(1-off*off))
		}
	}
	return c
}

// side is that of the picture of the face, which is then bent for each frame.
const side = 1024

// face is made once: it is the slow part.
var face = sync.OnceValue(func() *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, side, side))
	rows(side, func(row int) {
		for column := range side {
			var sum colour
			for _, sub := range [4][2]float64{{0.25, 0.25}, {0.75, 0.25}, {0.25, 0.75}, {0.75, 0.75}} {
				part := paint(2*(float64(column)+sub[0])/side-1, 2*(float64(row)+sub[1])/side-1)
				for i := range sum {
					sum[i] += part[i] / 4
				}
			}
			at := out.PixOffset(column, row)
			for i, v := range sum {
				out.Pix[at+i] = uint8(min(255, max(0, v)))
			}
			out.Pix[at+3] = 255
		}
	})
	return out
})

// rows shares the lines of a picture between the processors.
func rows(count int, do func(row int)) {
	var all sync.WaitGroup
	workers := runtime.GOMAXPROCS(0)
	for w := range workers {
		all.Go(func() {
			for row := w; row < count; row += workers {
				do(row)
			}
		})
	}
	all.Wait()
}

// grimace is how one scream bends the face.
type grimace struct {
	twist, jaw, bulge, lean float64
	eye                     eye // the one that swells
	shake                   float64
}

func pull(random func() float64) grimace {
	sign := 1.0
	if random() < 0.5 {
		sign = -1
	}
	return grimace{
		twist: sign * (0.15 + 0.3*random()),
		jaw:   0.25 + 0.35*random(),
		bulge: 0.35 + 0.3*random(),
		lean:  0.2 * (random() - 0.5),
		eye:   eyes[int(random()*float64(len(eyes)))%len(eyes)],
		shake: 6.28 * random(),
	}
}

// draw puts the face in out as it is at a moment. It shakes and never blinks: flashes are
// dangerous to some people. So the light is the same all along.
func (g grimace) draw(out *image.RGBA, at time.Duration) {
	t, from := at.Seconds(), face()
	size := out.Rect.Size()
	near := smooth(0, jumps.Seconds(), t)
	zoom := (0.12 + 0.98*near + 0.12*t) * float64(size.Y) / 2
	quake := 0.035 * near
	dx := quake * (math.Sin(61*t+g.shake) + 0.6*math.Sin(97*t))
	dy := quake * (math.Cos(53*t+g.shake) + 0.6*math.Sin(83*t))
	jaw := g.jaw * near * (0.8 + 0.2*math.Sin(19*t))
	twist := g.twist * near * (0.7 + 0.3*math.Sin(11*t))
	sin, cos := math.Sincos(g.lean + 0.05*math.Sin(37*t))
	rows(size.Y, func(row int) {
		for column := range size.X {
			x := (float64(column)+0.5-float64(size.X)/2)/zoom + dx
			y := (float64(row)+0.5-float64(size.Y)/2)/zoom + dy
			x, y = x*cos-y*sin, x*sin+y*cos
			x /= 1 + 0.25*near // the screen is wide
			x += twist * 0.5 * math.Sin(2.2*y)
			if y > 0 {
				y /= 1 + jaw*min(1, y)
			}
			if d := math.Hypot(x-g.eye.x, y-g.eye.y) / 0.42; d < 1 {
				k := 1 - g.bulge*near*(1-d*d)*(1-d*d)
				x, y = g.eye.x+(x-g.eye.x)*k, g.eye.y+(y-g.eye.y)*k
			}
			to := out.Pix[out.PixOffset(column, row):][:4:4]
			sample(from, (x+1)*side/2-0.5, (y+1)*side/2-0.5, to)
		}
	})
}

// sample reads between the pixels. The night is all around the face.
func sample(from *image.RGBA, x, y float64, to []uint8) {
	if !(x >= 0 && y >= 0 && x < side-1 && y < side-1) {
		to[0], to[1], to[2], to[3] = uint8(night[0]), uint8(night[1]), uint8(night[2]), 255
		return
	}
	i, j := int(x), int(y)
	u, v := x-float64(i), y-float64(j)
	p := from.Pix[from.PixOffset(i, j):]
	q := p[from.Stride:]
	for k := range 3 {
		above := float64(p[k])*(1-u) + float64(p[k+4])*u
		below := float64(q[k])*(1-u) + float64(q[k+4])*u
		to[k] = uint8(above*(1-v) + below*v)
	}
	to[3] = 255
}
