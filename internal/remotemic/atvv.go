package remotemic

import (
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

// ATVV, "Android TV Voice", is Google's protocol for the microphone of a
// Bluetooth LE remote. 0.4 and 1.0 differ in most messages.
const (
	version04 = 0x0004
	version10 = 0x0100

	// From the PC.
	getCaps   = 0x0A
	micOpen   = 0x0C
	micClose  = 0x0D
	micExtend = 0x0E

	// From the remote.
	audioStop    = 0x00
	audioStart   = 0x04
	startSearch  = 0x08 // the button
	audioSync    = 0x0A
	capsResponse = 0x0B
	micOpenError = 0x0C

	codec8k  = 1
	codec16k = 2

	headerSize  = 6   // of a frame: number, 0, value and index of the decoder
	frame04     = 134 // with its header
	frame10     = 120
	maxFrame    = 512 // the longest value of an attribute
	maxLost     = 10  // frames replaced by silence; more is another recording
	outputRate  = 16000
	shortestUse = outputRate * 3 / 10 // samples: less is a press, not a sentence
)

var capsRequest = []byte{getCaps, 0x01, 0x00, 0x00, codec8k | codec16k, 0x03}

var (
	errRefused  = errors.New("the remote refused to open its microphone")
	errReleased = errors.New("the button was released at once")
)

// session follows one recording. It knows neither time nor Bluetooth: send
// holds what to write after each call.
type session struct {
	version   int // 0 until the remote answered
	codec     byte
	frameSize int
	stream    byte
	opened    bool // asked for, or started by the button
	streaming bool
	ended     bool
	err       error
	samples   int // given out so far
	send      [][]byte

	decoder decoder
	pending []byte // pieces of a frame of 0.4
	piece   int    // length of the previous one
	number  uint16 // of the last frame
	numbers bool   // one was seen
	last    int16  // sample, to go from 8 to 16 kHz
	lost    int
	bad     int
}

// open asks for the microphone, in the version of the remote.
func (s *session) open() {
	s.opened = true
	if s.version >= version10 {
		s.send = append(s.send, []byte{micOpen, 0x00})
	} else {
		s.send = append(s.send, []byte{micOpen, 0x00, s.codec})
	}
}

// close is what to write at the end, if the remote did not stop by itself.
func (s *session) close() []byte {
	if s.version >= version10 {
		return []byte{micClose, s.stream}
	}
	return []byte{micClose}
}

// extend keeps the microphone open. 0.4 has no such message.
func (s *session) extend() []byte {
	if s.version < version10 {
		return nil
	}
	return []byte{micExtend, s.stream}
}

// control takes a message in. One that is too short is ignored.
func (s *session) control(data []byte) {
	if len(data) == 0 {
		return
	}
	switch data[0] {
	case capsResponse:
		s.caps(data)
	case startSearch:
		switch {
		case !s.streaming:
			s.open()
		case s.version < version10 && s.samples > 0:
			s.end() // some remotes of 0.4 say it again on release
		}
	case audioStart:
		s.start(data)
	case audioSync:
		// In 0.4 it only holds a frame number, which the frames have too.
		if s.version >= version10 && len(data) >= 7 {
			s.decoder.reset(int16(binary.BigEndian.Uint16(data[4:])), data[6])
		}
	case audioStop:
		if s.streaming { // otherwise it is the end of a previous one
			s.end()
		}
	case micOpenError:
		if !s.streaming {
			s.ended = true
			s.err = fmt.Errorf("%w: % x", errRefused, data[1:])
		}
	}
}

func (s *session) end() {
	s.ended = true
	if s.samples < shortestUse {
		s.err = errReleased
	}
}

func (s *session) caps(data []byte) {
	if len(data) < 7 {
		return
	}
	version := int(binary.BigEndian.Uint16(data[1:]))
	codecs := data[3]
	if version < version10 {
		codecs = data[4]
	} else if codecs&(codec8k|codec16k) == 0 {
		codecs = data[4] // some Xiaomi remotes swap the two bytes
	}
	s.version = max(version, 1)
	s.codec = codec8k
	if codecs&codec16k != 0 {
		s.codec = codec16k
	}
	s.frameSize = int(binary.BigEndian.Uint16(data[5:]))
	if s.frameSize <= headerSize || s.frameSize > maxFrame {
		s.frameSize = frame10
		if version < version10 {
			s.frameSize = frame04
		}
	}
}

func (s *session) start(data []byte) {
	if s.version == 0 {
		// The button was held before the remote said what it can do.
		s.version, s.codec, s.frameSize = version04, codec8k, frame04
		if len(data) >= 4 {
			s.version, s.frameSize = version10, frame10
		}
	}
	if s.version >= version10 && len(data) >= 4 {
		if data[2] == codec8k || data[2] == codec16k {
			s.codec = data[2]
		}
		s.stream = data[3]
	}
	s.opened, s.streaming = true, true
	s.decoder = decoder{}
	s.pending, s.piece, s.numbers = nil, 0, false
}

// audio takes a notification in and returns samples at 16 kHz.
func (s *session) audio(data []byte) []int16 {
	if !s.streaming || s.ended {
		return nil
	}
	if len(data) == 0 || len(data) > maxFrame {
		s.bad++
		return nil
	}
	var raw []int16
	switch {
	case s.version < version10:
		raw = s.pieces(data)
	case len(data) == s.frameSize+headerSize:
		raw = s.frame(data) // some remotes of 1.0 keep the header of 0.4
	default:
		// No header and no boundary: the state goes on from byte to byte, and
		// audioSync corrects it after a loss.
		raw = s.decoder.decode(nil, data)
	}
	out := s.resample(raw)
	s.samples += len(out)
	return out
}

// pieces gathers the frames of 0.4, which a slow link cuts. All pieces but the
// last one have the same length.
func (s *session) pieces(data []byte) []int16 {
	if len(data) == s.frameSize {
		s.pending, s.piece = nil, 0
		return s.frame(data)
	}
	last := s.piece > 0 && len(data) < s.piece
	s.pending = append(s.pending, data...)
	s.piece = len(data)
	if len(s.pending) == s.frameSize {
		whole := s.pending
		s.pending, s.piece = nil, 0
		return s.frame(whole)
	}
	if last || len(s.pending) > s.frameSize {
		// A piece was lost: the next one starts a frame, or will fail again.
		s.pending, s.piece = nil, 0
		s.bad++
	}
	return nil
}

// frame decodes a frame that carries its own state.
func (s *session) frame(data []byte) []int16 {
	number := binary.BigEndian.Uint16(data)
	size := 1 + 2*(len(data)-headerSize)
	var out []int16
	if s.numbers {
		gap := int(number - s.number - 1) // also right after 65535
		if number == s.number {
			return nil // sent twice
		}
		if gap > 0 && gap <= maxLost {
			s.lost += gap
			out = make([]int16, gap*size)
		}
	}
	s.number, s.numbers = number, true
	value := int16(binary.BigEndian.Uint16(data[3:]))
	s.decoder.reset(value, data[5])
	return s.decoder.decode(append(out, value), data[headerSize:])
}

func (s *session) resample(raw []int16) []int16 {
	if s.codec != codec8k {
		return raw
	}
	out := make([]int16, 0, 2*len(raw))
	for _, v := range raw {
		out = append(out, int16((int(s.last)+int(v))/2), v)
		s.last = v
	}
	return out
}

// limits bound each wait: somebody is speaking meanwhile, and the microphone of
// the PC can take over.
type limits struct {
	caps   time.Duration // for the first answer
	start  time.Duration // for the microphone to open
	first  time.Duration // for the first sound after that
	idle   time.Duration // between two sounds
	extend time.Duration // between two messages to keep it open
}

var usual = limits{
	caps: 700 * time.Millisecond, start: 800 * time.Millisecond, first: 700 * time.Millisecond,
	idle: 700 * time.Millisecond, extend: 8 * time.Second,
}
