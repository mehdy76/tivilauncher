// Package volumebar shows the volume over whatever fills the screen, for a moment.
package volumebar

import (
	"image"
	"image/color"
	"math"
)

// Sizes on a screen 1080 pixels high.
const (
	barWidth, barHeight   = 620, 92
	top                   = 48 // from the edge of the screen
	trackLeft, trackRight = 112, 500
	trackHeight           = 14
	textLeft, textRight   = 512, 584
	textHeight            = 40
)

// Look is that of the theme. It is mirrored in frontend/src/themes/volume.ts.
type Look struct {
	Ground [3]uint8 `json:"ground"`
	Ink    [3]uint8 `json:"ink"`
	Accent [3]uint8 `json:"accent"`
	// Of the corners, on a screen 1080 pixels high.
	PanelRound float64 `json:"panelRound"`
	TrackRound float64 `json:"trackRound"`
	Font       string  `json:"font"`
}

// neutral shows until the page tells its theme.
var neutral = Look{
	Ground: [3]uint8{18, 18, 20}, Ink: [3]uint8{255, 255, 255}, Accent: [3]uint8{255, 255, 255},
	PanelRound: barHeight, TrackRound: trackHeight, Font: "Segoe UI",
}

// Opacities.
const (
	solid       = 255
	groundSolid = 235
	edgeFaint   = 46
	trackFaint  = 64
	mutedFaint  = 130
)

func shade(c [3]uint8, opacity uint8) color.NRGBA { return color.NRGBA{c[0], c[1], c[2], opacity} }

// textColour is also that of the loudspeaker.
func (l Look) textColour(muted bool) color.NRGBA {
	if muted {
		return shade(l.Ink, mutedFaint)
	}
	return shade(l.Ink, solid)
}

type point struct{ x, y float64 }

// The body of the loudspeaker, its back to the left.
var speaker = []point{{38, 38}, {49, 38}, {63, 25}, {63, 67}, {49, 54}, {38, 54}}

// percent is what the bar says, as Windows rounds it.
func percent(level float32) int {
	return int(math.Round(float64(min(1, max(0, level))) * 100))
}

// draw paints all but the number, whose place is left empty. scale is 2 on a 4K screen.
func draw(look Look, level float32, muted bool, scale float64) *image.RGBA {
	picture := image.NewRGBA(image.Rect(0, 0, int(math.Ceil(barWidth*scale)), int(math.Ceil(barHeight*scale))))
	// distance is how far a point is out of a shape, negative inside.
	fill := func(c color.NRGBA, left, above, right, below float64, distance func(p point) float64) {
		area := image.Rect(int(left*scale), int(above*scale), int(math.Ceil(right*scale)), int(math.Ceil(below*scale))).Intersect(picture.Rect)
		for y := area.Min.Y; y < area.Max.Y; y++ {
			for x := area.Min.X; x < area.Max.X; x++ {
				p := point{(float64(x) + 0.5) / scale, (float64(y) + 0.5) / scale}
				blend(picture, x, y, c, min(1, max(0, 0.5-distance(p)*scale)))
			}
		}
	}
	whole := func(p point) float64 { return box(p, 0, 0, barWidth, barHeight, look.PanelRound) }
	fill(shade(look.Ground, groundSolid), 0, 0, barWidth, barHeight, whole)
	fill(shade(look.Ink, edgeFaint), 0, 0, barWidth, barHeight, func(p point) float64 { return math.Abs(whole(p)+1) - 1 })

	sound, loud := look.textColour(muted), shade(look.Accent, solid)
	if muted {
		loud = sound
	}
	fill(sound, 34, 20, 68, 72, func(p point) float64 { return polygon(p, speaker) - 1.5 })
	if muted {
		cross := func(p point) float64 {
			return min(segment(p, point{75, 38}, point{91, 54}), segment(p, point{75, 54}, point{91, 38})) - 2.5
		}
		fill(shade(look.Ink, solid), 70, 32, 96, 60, cross)
	} else {
		for i, from := range []float32{0, 0.5} { // one wave, then two
			if level > from {
				radius := float64(14 + 11*i)
				fill(sound, 66, 16, 100, 76, func(p point) float64 { return wave(p, point{63, 46}, radius) - 2.5 })
			}
		}
	}

	const above = (barHeight - trackHeight) / 2
	fill(shade(look.Ink, trackFaint), trackLeft, above, trackRight, above+trackHeight, func(p point) float64 {
		return box(p, trackLeft, above, trackRight, above+trackHeight, look.TrackRound)
	})
	if level > 0 {
		// Never shorter than it is high, to stay round.
		end := trackLeft + max(trackHeight, float64(min(1, level))*(trackRight-trackLeft))
		fill(loud, trackLeft, above, end, above+trackHeight, func(p point) float64 {
			return box(p, trackLeft, above, end, above+trackHeight, look.TrackRound)
		})
	}
	return picture
}

// blend lays a colour over a pixel, whose own are already multiplied by its opacity.
func blend(picture *image.RGBA, x, y int, c color.NRGBA, coverage float64) {
	if coverage <= 0 {
		return
	}
	a := coverage * float64(c.A) / 255
	pixel := picture.Pix[picture.PixOffset(x, y):][:4]
	for i, v := range [4]uint8{c.R, c.G, c.B, 255} {
		pixel[i] = uint8(math.Round(float64(v)*a + float64(pixel[i])*(1-a)))
	}
}

// box has round corners, at most half as large as it is high.
func box(p point, left, above, right, below, round float64) float64 {
	round = min(max(0, round), (below-above)/2)
	x := math.Abs(p.x-(left+right)/2) - (right-left)/2 + round
	y := math.Abs(p.y-(above+below)/2) - (below-above)/2 + round
	return math.Hypot(max(0, x), max(0, y)) + min(0, max(x, y)) - round
}

// segment is the distance to a line between two points.
func segment(p, a, b point) float64 {
	dx, dy := b.x-a.x, b.y-a.y
	t := 0.0
	if length := dx*dx + dy*dy; length > 0 {
		t = min(1, max(0, ((p.x-a.x)*dx+(p.y-a.y)*dy)/length))
	}
	return math.Hypot(p.x-a.x-t*dx, p.y-a.y-t*dy)
}

// wave is the distance to an arc of a circle, open to the left.
func wave(p, centre point, radius float64) float64 {
	const half = math.Pi / 4
	x, y := p.x-centre.x, math.Abs(p.y-centre.y)
	if math.Atan2(y, x) <= half {
		return math.Abs(math.Hypot(x, y) - radius)
	}
	return math.Hypot(x-radius*math.Cos(half), y-radius*math.Sin(half))
}

func polygon(p point, corners []point) float64 {
	distance, inside := math.Inf(1), false
	for i, a := range corners {
		b := corners[(i+1)%len(corners)]
		distance = min(distance, segment(p, a, b))
		if (a.y > p.y) != (b.y > p.y) && p.x < (b.x-a.x)*(p.y-a.y)/(b.y-a.y)+a.x {
			inside = !inside
		}
	}
	if inside {
		return -distance
	}
	return distance
}
