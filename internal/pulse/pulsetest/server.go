// Package pulsetest is a false sound server, for the tests of what speaks to one.
package pulsetest

import (
	"encoding/binary"
	"math"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"tivilauncher/internal/pulse"
)

// Sink is an output of the server, or a source.
type Sink struct {
	Index   uint32
	Name    string
	Volumes []uint32
	Muted   bool
	Monitor uint32 // see pulse.Device
}

// Input is what a program plays.
type Input struct {
	Index, Client, Sink uint32
	Muted, Corked       bool
	PID                 string // left out when empty
	Peak                float32
}

// Server holds what the server knows. Change it before the client asks, or under Lock.
type Server struct {
	sync.Mutex
	Sinks   []Sink // the first one is the default
	Sources []Sink // the first one is the default
	Inputs  []Input
	Clients map[uint32]string // number of the client to that of its process

	Played    []byte // all that was played
	Triggered bool
	Drained   bool
	// Record is what a stream of recording receives, piece by piece.
	Record [][]byte
	// Recorded are the sinks inputs that recordings asked for.
	Recorded []uint32
}

// Start serves s on a socket of its own, and points the clients to it.
func Start(t testing.TB, s *Server) {
	// Short: the path of a socket is limited to about 100 bytes.
	dir, err := os.MkdirTemp("", "pulse")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "native")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = listener.Close()
		_ = os.RemoveAll(dir)
	})
	t.Setenv("PULSE_SERVER", "unix:"+path)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go s.serve(conn)
		}
	}()
}

func (s *Server) serve(conn net.Conn) {
	defer conn.Close()
	for {
		channel, payload, err := pulse.ReadPacket(conn)
		if err != nil {
			return
		}
		if channel != pulse.Control {
			s.Lock()
			s.Played = append(s.Played, payload...)
			s.Unlock()
			// Ask for as much again.
			ask(conn, channel, uint32(len(payload)))
			continue
		}
		r := pulse.NewReader(payload)
		command, tag := r.U32(), r.U32()
		w := &pulse.Writer{}
		w.U32(pulse.CommandReply, tag)
		var after func()
		s.Lock()
		ok := s.answer(command, r, w, conn, &after)
		s.Unlock()
		if !ok {
			w = &pulse.Writer{}
			w.U32(pulse.CommandError, tag, uint32(pulse.NoEntity))
		}
		if pulse.WritePacket(conn, pulse.Control, w.Bytes()) != nil {
			return
		}
		if after != nil {
			after()
		}
	}
}

func ask(conn net.Conn, stream, n uint32) {
	w := &pulse.Writer{}
	w.U32(pulse.CommandRequest, pulse.Invalid, stream, n)
	_ = pulse.WritePacket(conn, pulse.Control, w.Bytes())
}

func find(list []Sink, index uint32, name string) int {
	if name == pulse.DefaultSink || name == pulse.DefaultSource {
		name = ""
		if len(list) > 0 {
			name = list[0].Name
		}
	}
	return slices.IndexFunc(list, func(d Sink) bool { return d.Index == index || name != "" && d.Name == name })
}

func (s *Server) answer(command uint32, r *pulse.Reader, w *pulse.Writer, conn net.Conn, after *func()) bool {
	switch command {
	case pulse.CommandAuth:
		w.U32(35)
	case pulse.CommandSetClientName:
		w.U32(1)
	case pulse.CommandGetSinkInfo, pulse.CommandGetSourceInfo:
		list := s.Sinks
		if command == pulse.CommandGetSourceInfo {
			list = s.Sources
		}
		i := find(list, r.U32(), r.String())
		if i < 0 {
			return false
		}
		device(w, list[i])
	case pulse.CommandGetSinkInfoList:
		for _, d := range s.Sinks {
			device(w, d)
		}
	case pulse.CommandGetSourceInfoList:
		for _, d := range s.Sources {
			device(w, d)
		}
	case pulse.CommandSetSinkVolume:
		index, _, volumes := r.U32(), r.String(), r.CVolume()
		i := find(s.Sinks, index, "")
		if i < 0 {
			return false
		}
		s.Sinks[i].Volumes = volumes
	case pulse.CommandSetSinkMute:
		index, _, muted := r.U32(), r.String(), r.Bool()
		i := find(s.Sinks, index, "")
		if i < 0 {
			return false
		}
		s.Sinks[i].Muted = muted
	case pulse.CommandGetSinkInputInfoList:
		for _, in := range s.Inputs {
			input(w, in)
		}
	case pulse.CommandGetClientInfoList:
		for index, pid := range s.Clients {
			w.U32(index)
			w.String("client")
			w.U32(pulse.Invalid)
			w.String("test")
			w.Proplist(map[string]string{"application.process.id": pid})
		}
	case pulse.CommandSetSinkInputMute:
		index, muted := r.U32(), r.Bool()
		i := slices.IndexFunc(s.Inputs, func(in Input) bool { return in.Index == index })
		if i < 0 {
			return false
		}
		s.Inputs[i].Muted = muted
	case pulse.CommandCreatePlaybackStream:
		w.U32(0, 1, 4096) // stream, sink input, what is asked for at once
	case pulse.CommandTriggerPlayback:
		s.Triggered = true
	case pulse.CommandDrainPlaybackStream:
		s.Drained = true
	case pulse.CommandGetPlaybackLatency:
		w.Usec(20000)
	case pulse.CommandCreateRecordStream:
		pieces := s.Record
		r.Spec()
		r.Map()
		r.U32()
		_ = r.String()
		r.U32()
		r.Bool()
		r.U32()
		for range 9 {
			r.Bool()
		}
		r.Proplist()
		direct := r.U32()
		if direct != pulse.Invalid {
			s.Recorded = append(s.Recorded, direct)
			pieces = nil
			for _, in := range s.Inputs {
				if in.Index == direct {
					pieces = peaks(in.Peak)
				}
			}
		}
		w.U32(7, 2) // stream, source output
		*after = func() {
			for _, piece := range pieces {
				_ = pulse.WritePacket(conn, 7, piece)
			}
		}
	case pulse.CommandDeletePlaybackStream, pulse.CommandDeleteRecordStream:
	default:
		return false
	}
	return true
}

func device(w *pulse.Writer, d Sink) {
	w.U32(d.Index)
	w.String(d.Name)
	w.String("a device")
	w.Spec(pulse.Spec{Format: pulse.S16LE, Channels: uint8(len(d.Volumes)), Rate: 48000})
	w.Map(make([]byte, len(d.Volumes)))
	w.U32(pulse.Invalid)
	w.CVolume(d.Volumes)
	w.Bool(d.Muted)
	w.U32(d.Monitor)
	w.String("")
	w.Usec(0)
	w.String("test")
	w.U32(0)
	w.Proplist(map[string]string{"device.class": "sound"})
	w.Usec(0)
	w.Volume(pulse.Norm)
	w.U32(0, 0, pulse.Invalid)
	w.U32(1) // one port
	w.String("port")
	w.String("a port")
	w.U32(1, 0)
	w.String("port")
	w.U8(1)
	w.Format(1, nil)
}

func input(w *pulse.Writer, in Input) {
	w.U32(in.Index)
	w.String("playback")
	w.U32(pulse.Invalid, in.Client, in.Sink)
	w.Spec(pulse.Spec{Format: pulse.S16LE, Channels: 2, Rate: 48000})
	w.Map([]byte{1, 2})
	w.CVolume([]uint32{pulse.Norm, pulse.Norm})
	w.Usec(0)
	w.Usec(0)
	w.String("")
	w.String("test")
	w.Bool(in.Muted)
	properties := map[string]string{"media.name": "film"}
	if in.PID != "" {
		properties["application.process.id"] = in.PID
	}
	w.Proplist(properties)
	w.Bool(in.Corked, true, true)
	w.Format(1, nil)
}

// peaks are what a measure of this level receives.
func peaks(level float32) [][]byte {
	piece := binary.LittleEndian.AppendUint32(nil, math.Float32bits(level))
	return [][]byte{piece, piece, piece, piece, piece, piece, piece, piece}
}
