package pulse

import (
	"encoding/binary"
	"errors"
	"time"
)

// A message is a "tagstruct": each value comes after a byte that says what it is.
// Numbers are big endian.
const (
	tagString     = 't'
	tagNullString = 'N'
	tagU32        = 'L'
	tagU8         = 'B'
	tagSampleSpec = 'a'
	tagArbitrary  = 'x'
	tagTrue       = '1'
	tagFalse      = '0'
	tagUsec       = 'U'
	tagTimeval    = 'T'
	tagChannelMap = 'm'
	tagCVolume    = 'v'
	tagProplist   = 'P'
	tagVolume     = 'V'
	tagFormat     = 'f'
)

var errMessage = errors.New("pulse: unreadable message")

// Writer builds a message.
type Writer struct{ b []byte }

// Bytes is the message so far.
func (w *Writer) Bytes() []byte { return w.b }

// U32 adds numbers.
func (w *Writer) U32(values ...uint32) {
	for _, v := range values {
		w.b = binary.BigEndian.AppendUint32(append(w.b, tagU32), v)
	}
}

// U8 adds a byte.
func (w *Writer) U8(v uint8) { w.b = append(w.b, tagU8, v) }

// Bool adds true or false.
func (w *Writer) Bool(values ...bool) {
	for _, v := range values {
		if v {
			w.b = append(w.b, tagTrue)
		} else {
			w.b = append(w.b, tagFalse)
		}
	}
}

// String adds a text. An empty one is sent as none, which the server takes for
// "the default one".
func (w *Writer) String(s string) {
	if s == "" {
		w.b = append(w.b, tagNullString)
		return
	}
	w.b = append(append(append(w.b, tagString), s...), 0)
}

// Spec adds the format of a sound.
func (w *Writer) Spec(s Spec) {
	w.b = binary.BigEndian.AppendUint32(append(w.b, tagSampleSpec, s.Format, s.Channels), s.Rate)
}

// Map adds the places of the channels.
func (w *Writer) Map(positions []byte) {
	w.b = append(append(w.b, tagChannelMap, byte(len(positions))), positions...)
}

// CVolume adds the volume of each channel.
func (w *Writer) CVolume(v []uint32) {
	w.b = append(w.b, tagCVolume, byte(len(v)))
	for _, x := range v {
		w.b = binary.BigEndian.AppendUint32(w.b, x)
	}
}

// Volume adds one volume.
func (w *Writer) Volume(v uint32) { w.b = binary.BigEndian.AppendUint32(append(w.b, tagVolume), v) }

// Usec adds a time.
func (w *Writer) Usec(v uint64) { w.b = binary.BigEndian.AppendUint64(append(w.b, tagUsec), v) }

// Timeval adds a moment, in seconds and microseconds.
func (w *Writer) Timeval(t time.Time) {
	w.b = binary.BigEndian.AppendUint32(append(w.b, tagTimeval), uint32(t.Unix()))
	w.b = binary.BigEndian.AppendUint32(w.b, uint32(t.Nanosecond()/1000))
}

// Format adds the encoding of a sound.
func (w *Writer) Format(encoding uint8, properties map[string]string) {
	w.b = append(w.b, tagFormat)
	w.U8(encoding)
	w.Proplist(properties)
}

// Proplist adds properties, which are texts here.
func (w *Writer) Proplist(properties map[string]string) {
	w.b = append(w.b, tagProplist)
	for key, value := range properties {
		w.String(key)
		n := uint32(len(value) + 1)
		w.U32(n)
		w.b = binary.BigEndian.AppendUint32(append(w.b, tagArbitrary), n)
		w.b = append(append(w.b, value...), 0)
	}
	w.b = append(w.b, tagNullString)
}

// Reader reads a message. After the first error it only gives zeros.
type Reader struct {
	b   []byte
	err error
}

// NewReader reads a message.
func NewReader(b []byte) *Reader { return &Reader{b: b} }

// Err is why the message could not be read.
func (r *Reader) Err() error { return r.err }

// More reports whether something is left to read.
func (r *Reader) More() bool { return r.err == nil && len(r.b) > 0 }

func (r *Reader) take(n int) []byte {
	if r.err != nil || n < 0 || n > len(r.b) {
		r.err = errMessage
		return nil
	}
	out := r.b[:n]
	r.b = r.b[n:]
	return out
}

func (r *Reader) tag(want byte) bool {
	got := r.take(1)
	if got != nil && got[0] != want {
		r.err = errMessage
	}
	return r.err == nil
}

func (r *Reader) number() uint32 {
	if b := r.take(4); b != nil {
		return binary.BigEndian.Uint32(b)
	}
	return 0
}

func (r *Reader) byte() byte {
	if b := r.take(1); b != nil {
		return b[0]
	}
	return 0
}

// U32 reads a number.
func (r *Reader) U32() uint32 {
	if !r.tag(tagU32) {
		return 0
	}
	return r.number()
}

// U8 reads a byte.
func (r *Reader) U8() uint8 {
	if !r.tag(tagU8) {
		return 0
	}
	return r.byte()
}

// Bool reads true or false.
func (r *Reader) Bool() bool {
	switch r.byte() {
	case tagTrue:
		return true
	case tagFalse:
		return false
	}
	r.err = errMessage
	return false
}

// String reads a text, empty when there is none.
func (r *Reader) String() string {
	switch r.byte() {
	case tagNullString:
		return ""
	case tagString:
		for i, c := range r.b {
			if c == 0 {
				s := string(r.b[:i])
				r.b = r.b[i+1:]
				return s
			}
		}
	}
	r.err = errMessage
	return ""
}

// Spec reads the format of a sound.
func (r *Reader) Spec() Spec {
	if !r.tag(tagSampleSpec) {
		return Spec{}
	}
	return Spec{Format: r.byte(), Channels: r.byte(), Rate: r.number()}
}

// Map reads the places of the channels.
func (r *Reader) Map() []byte {
	if !r.tag(tagChannelMap) {
		return nil
	}
	return r.take(int(r.byte()))
}

// CVolume reads the volume of each channel.
func (r *Reader) CVolume() []uint32 {
	if !r.tag(tagCVolume) {
		return nil
	}
	v := make([]uint32, r.byte())
	for i := range v {
		v[i] = r.number()
	}
	return v
}

// Volume reads one volume.
func (r *Reader) Volume() uint32 {
	if !r.tag(tagVolume) {
		return 0
	}
	return r.number()
}

// Usec reads a time.
func (r *Reader) Usec() uint64 {
	if !r.tag(tagUsec) {
		return 0
	}
	high := r.number()
	return uint64(high)<<32 | uint64(r.number())
}

// Format reads the encoding of a sound, which nobody here needs.
func (r *Reader) Format() {
	if r.tag(tagFormat) {
		r.U8()
		r.Proplist()
	}
}

// Proplist reads properties. Their values are texts, but for a few.
func (r *Reader) Proplist() map[string]string {
	if !r.tag(tagProplist) {
		return nil
	}
	out := map[string]string{}
	for r.err == nil {
		key := r.String()
		if key == "" {
			break
		}
		n := r.U32()
		if !r.tag(tagArbitrary) || r.number() != n {
			r.err = errMessage
			break
		}
		value := r.take(int(n))
		if len(value) > 0 && value[len(value)-1] == 0 {
			value = value[:len(value)-1]
		}
		out[key] = string(value)
	}
	return out
}
