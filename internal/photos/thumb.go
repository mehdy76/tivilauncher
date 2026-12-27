package photos

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png" // to decode them
	"io"
)

const (
	// A tile of the grid is about 440x330 on a 1080p screen.
	thumbShort = 340
	thumbLong  = 640
	quality    = 80
	// Larger pictures would take too much memory of a small PC.
	maxPixels = 120_000_000
)

var errTooLarge = errors.New("too large to make small")

// shrink makes the small picture of a JPEG or PNG, turned the way the camera
// held it.
func shrink(r io.ReadSeeker, orientation int) ([]byte, error) {
	config, _, err := image.DecodeConfig(r)
	if err != nil {
		return nil, err
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > maxPixels/config.Height {
		return nil, errTooLarge
	}
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	src, _, err := image.Decode(r)
	if err != nil {
		return nil, err
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	// Never larger than the original.
	scale := min(1, float64(thumbShort)/float64(min(w, h)), float64(thumbLong)/float64(max(w, h)))
	small := average(src, max(1, int(float64(w)*scale)), max(1, int(float64(h)*scale)))
	var out bytes.Buffer
	if err := jpeg.Encode(&out, turn(small, orientation), &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// average makes each pixel of the small picture the mean of those it covers,
// taking a few of them when there are many: enough for a tile, and much faster.
func average(src image.Image, w, h int) *image.RGBA {
	const samples = 4 // by side
	b := src.Bounds()
	at := sampler(src)
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		top, high := y*b.Dy()/h, max(1, (y+1)*b.Dy()/h-y*b.Dy()/h)
		nh := min(samples, high)
		for x := range w {
			left, wide := x*b.Dx()/w, max(1, (x+1)*b.Dx()/w-x*b.Dx()/w)
			nw := min(samples, wide)
			var r, g, bl uint32
			for j := range nh {
				for i := range nw {
					cr, cg, cb := at(b.Min.X+left+(2*i+1)*wide/(2*nw), b.Min.Y+top+(2*j+1)*high/(2*nh))
					r, g, bl = r+uint32(cr), g+uint32(cg), bl+uint32(cb)
				}
			}
			n := uint32(nw * nh)
			o := out.PixOffset(x, y)
			out.Pix[o], out.Pix[o+1], out.Pix[o+2], out.Pix[o+3] = uint8(r/n), uint8(g/n), uint8(bl/n), 0xff
		}
	}
	return out
}

// sampler reads a pixel, without the cost of At for the pictures of a camera.
func sampler(src image.Image) func(x, y int) (r, g, b uint8) {
	switch s := src.(type) {
	case *image.YCbCr:
		return func(x, y int) (uint8, uint8, uint8) {
			c := s.COffset(x, y)
			return color.YCbCrToRGB(s.Y[s.YOffset(x, y)], s.Cb[c], s.Cr[c])
		}
	case *image.Gray:
		return func(x, y int) (uint8, uint8, uint8) {
			v := s.Pix[s.PixOffset(x, y)]
			return v, v, v
		}
	}
	// Transparent parts show over black, like in the page.
	one := image.NewRGBA(image.Rect(0, 0, 1, 1))
	return func(x, y int) (uint8, uint8, uint8) {
		draw.Draw(one, one.Rect, src, image.Pt(x, y), draw.Src)
		return one.Pix[0], one.Pix[1], one.Pix[2]
	}
}

// turn applies an orientation of EXIF, 2 to 8.
func turn(src *image.RGBA, orientation int) *image.RGBA {
	if orientation < 2 || orientation > 8 {
		return src
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	outW, outH := w, h
	if orientation >= 5 {
		outW, outH = h, w
	}
	out := image.NewRGBA(image.Rect(0, 0, outW, outH))
	for y := range outH {
		for x := range outW {
			var sx, sy int
			switch orientation {
			case 2: // mirrored
				sx, sy = w-1-x, y
			case 3: // upside down
				sx, sy = w-1-x, h-1-y
			case 4:
				sx, sy = x, h-1-y
			case 5:
				sx, sy = y, x
			case 6: // a quarter turn clockwise
				sx, sy = y, h-1-x
			case 7:
				sx, sy = w-1-y, h-1-x
			case 8:
				sx, sy = w-1-y, x
			}
			out.SetRGBA(x, y, src.RGBAAt(sx, sy))
		}
	}
	return out
}
