package speech

import (
	"encoding/binary"
	"errors"
	"math"
	"os"
)

// sound is mono, between -1 and 1.
type sound struct {
	samples []float32
	rate    int
}

var errWAV = errors.New("expected a WAV file, mono, of 16 bits or 32 bits in floating point")

func readVoice(path string) (sound, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return sound{}, err
	}
	return readWAV(data)
}

// readWAV reads the recording of a voice.
func readWAV(data []byte) (sound, error) {
	le := binary.LittleEndian
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return sound{}, errWAV
	}
	var s sound
	width := 0 // of a sample, in bytes
	for data = data[12:]; len(data) >= 8; {
		name, size := string(data[:4]), int(le.Uint32(data[4:]))
		data = data[8:]
		size = min(size, len(data)) // a file written as it was recorded
		body := data[:size]
		switch name {
		case "fmt ":
			if size < 16 || le.Uint16(body[2:]) != 1 {
				return sound{}, errWAV
			}
			switch [2]uint16{le.Uint16(body), le.Uint16(body[14:])} {
			case [2]uint16{1, 16}:
				width = 2
			case [2]uint16{3, 32}:
				width = 4
			default:
				return sound{}, errWAV
			}
			s.rate = int(le.Uint32(body[4:]))
		case "data":
			if width == 0 || s.rate <= 0 || size < width {
				return sound{}, errWAV
			}
			s.samples = make([]float32, size/width)
			for i := range s.samples {
				if width == 2 {
					s.samples[i] = float32(int16(le.Uint16(body[2*i:]))) / 32768
				} else {
					s.samples[i] = math.Float32frombits(le.Uint32(body[4*i:]))
				}
			}
			return s, nil
		}
		data = data[min(size+size%2, len(data)):]
	}
	return sound{}, errWAV
}

// pcm is the sound as Windows plays it: 16 bits, little endian.
func (s sound) pcm() []byte {
	out := make([]byte, 0, 2*len(s.samples))
	for _, v := range s.samples {
		out = binary.LittleEndian.AppendUint16(out, uint16(int16(max(-1, min(1, v))*32767)))
	}
	return out
}
