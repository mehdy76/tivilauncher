package photos

import (
	"bytes"
	"encoding/binary"
	"io"
	"time"
)

// Only the start of a file is read for what the camera wrote: it is at the head of
// a JPEG, and a network share is slow.
const headBytes = 256 << 10

// meta is what a camera wrote in a file.
type meta struct {
	taken       time.Time // zero when unknown
	orientation int       // 1 to 8, as EXIF numbers them
}

// readMeta finds the EXIF block of a JPEG, PNG or WebP file. A file without one,
// or a broken one, simply tells nothing.
func readMeta(r io.Reader) meta {
	head, _ := io.ReadAll(io.LimitReader(r, headBytes))
	return parseTIFF(findExif(head))
}

// findExif returns the TIFF structure that EXIF is, or nil.
func findExif(b []byte) []byte {
	switch {
	case len(b) > 4 && b[0] == 0xff && b[1] == 0xd8:
		for i := 2; i+4 <= len(b) && b[i] == 0xff; {
			marker, size := b[i+1], int(binary.BigEndian.Uint16(b[i+2:]))
			if marker == 0xda || size < 2 { // the picture starts
				return nil
			}
			segment := b[i+4 : min(len(b), i+2+size)]
			if rest, ok := bytes.CutPrefix(segment, []byte("Exif\x00\x00")); ok && marker == 0xe1 {
				return rest
			}
			i += 2 + size
		}
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return chunk(b[8:], binary.BigEndian, "eXIf", true)
	case len(b) > 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		found := chunk(b[12:], binary.LittleEndian, "EXIF", false)
		found, _ = bytes.CutPrefix(found, []byte("Exif\x00\x00"))
		return found
	}
	return nil
}

// chunk walks the chunks of a PNG (length, name, data, CRC) or of a RIFF file
// (name, length, data, padded to an even size).
func chunk(b []byte, order binary.ByteOrder, name string, png bool) []byte {
	for len(b) >= 8 {
		size, kind := order.Uint32(b), string(b[4:8])
		if !png {
			size, kind = order.Uint32(b[4:]), string(b[:4])
		}
		data := b[8:]
		if kind == name {
			return data[:min(uint64(len(data)), uint64(size))]
		}
		skip := uint64(size) + uint64(size%2)
		if png {
			skip = uint64(size) + 4
		}
		if skip > uint64(len(data)) {
			return nil
		}
		b = data[skip:]
	}
	return nil
}

// Tags of EXIF.
const (
	tagOrientation = 0x0112
	tagDateTime    = 0x0132
	tagExifIFD     = 0x8769
	tagOriginal    = 0x9003
)

func parseTIFF(b []byte) meta {
	m := meta{orientation: 1}
	if len(b) < 8 {
		return m
	}
	var order binary.ByteOrder = binary.LittleEndian
	switch string(b[:2]) {
	case "MM":
		order = binary.BigEndian
	case "II":
	default:
		return m
	}
	var changed time.Time
	exif := uint32(0)
	walk := func(at uint32, each func(tag uint16, entry []byte)) {
		if uint64(at)+2 > uint64(len(b)) {
			return
		}
		for i := range int(order.Uint16(b[at:])) {
			start := int(at) + 2 + 12*i
			if start+12 > len(b) {
				return
			}
			each(order.Uint16(b[start:]), b[start:start+12])
		}
	}
	date := func(entry []byte) time.Time {
		const layout = "2006:01:02 15:04:05"
		at := uint64(order.Uint32(entry[8:]))
		if order.Uint32(entry[4:]) < uint32(len(layout)) || at+uint64(len(layout)) > uint64(len(b)) {
			return time.Time{}
		}
		t, err := time.ParseInLocation(layout, string(b[at:at+uint64(len(layout))]), time.Local)
		if err != nil || t.Year() < 1900 {
			return time.Time{}
		}
		return t
	}
	walk(order.Uint32(b[4:]), func(tag uint16, entry []byte) {
		switch tag {
		case tagOrientation:
			if o := int(order.Uint16(entry[8:])); o >= 1 && o <= 8 {
				m.orientation = o
			}
		case tagDateTime:
			changed = date(entry)
		case tagExifIFD:
			exif = order.Uint32(entry[8:])
		}
	})
	if exif != 0 {
		walk(exif, func(tag uint16, entry []byte) {
			if tag == tagOriginal {
				m.taken = date(entry)
			}
		})
	}
	if m.taken.IsZero() {
		m.taken = changed
	}
	return m
}
