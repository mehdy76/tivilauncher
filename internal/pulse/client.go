// Package pulse speaks to the sound server of Linux: PulseAudio, or PipeWire,
// which answers in the same way.
//
// It writes the native protocol itself rather than loading libpulse: that library
// works with callbacks on a loop and large structures that would have to be
// declared by hand, without cgo to check them, while the few messages needed here
// are small, and can be tried against a false server on any machine.
package pulse

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The commands, from pulsecore/native-common.h.
const (
	CommandError                = 0
	CommandReply                = 2
	CommandCreatePlaybackStream = 3
	CommandDeletePlaybackStream = 4
	CommandCreateRecordStream   = 5
	CommandDeleteRecordStream   = 6
	CommandAuth                 = 8
	CommandSetClientName        = 9
	CommandDrainPlaybackStream  = 12
	CommandGetPlaybackLatency   = 14
	CommandGetServerInfo        = 20
	CommandGetSinkInfo          = 21
	CommandGetSinkInfoList      = 22
	CommandGetSourceInfo        = 23
	CommandGetSourceInfoList    = 24
	CommandGetClientInfoList    = 28
	CommandGetSinkInputInfoList = 30
	CommandSetSinkVolume        = 36
	CommandSetSinkMute          = 39
	CommandTriggerPlayback      = 43
	CommandRequest              = 61
	CommandPlaybackKilled       = 64
	CommandRecordKilled         = 65
	CommandSetSinkInputMute     = 69
)

const (
	// Version is the version of the protocol spoken here, that of PulseAudio 14:
	// the answers have their shape whatever the server.
	Version = 32
	// oldest is the version that the messages below need, of 2011.
	oldest = 22
	// Control is the channel of the orders; the others carry sound.
	Control = 0xFFFFFFFF
	// Invalid is "none" for a number of sink, source or stream.
	Invalid = 0xFFFFFFFF

	largest     = 16 << 20 // more than any answer
	replyTime   = 5 * time.Second
	cookieBytes = 256
)

// ErrClosed is the answer of a connection that is over.
var ErrClosed = errors.New("pulse: the sound server is gone")

// Error is a refusal of the server.
type Error uint32

// NoEntity is what the server answers about something that is not there.
const NoEntity Error = 5

func (e Error) Error() string { return fmt.Sprintf("pulse: the server answered error %d", uint32(e)) }

// Client is a connection to the server. It can be used from any goroutine.
type Client struct {
	conn    net.Conn
	version uint32

	writing sync.Mutex // one packet at a time

	mu        sync.Mutex
	tag       uint32
	waiting   map[uint32]waiter
	playbacks map[uint32]*Playback
	records   map[uint32]*Record
	closed    bool
}

type waiter struct {
	got chan reply
	// first runs as the answer is read, before what follows it: a stream must be
	// known before its sound, or the requests for it, arrive.
	first func(r *Reader)
}

type reply struct {
	data *Reader
	err  error
}

// Dial connects to the server of the user, under this name.
func Dial(name string) (*Client, error) {
	path := socket()
	conn, err := net.DialTimeout("unix", path, replyTime)
	if err != nil {
		return nil, fmt.Errorf("pulse: no sound server: %w", err)
	}
	c := &Client{conn: conn, waiting: map[uint32]waiter{}, playbacks: map[uint32]*Playback{}, records: map[uint32]*Record{}}
	go c.read()
	if err := c.greet(name); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

// socket follows what libpulse does, for the sockets of this machine only.
func socket() string {
	for _, server := range strings.Fields(os.Getenv("PULSE_SERVER")) {
		if strings.HasPrefix(server, "{") { // of which machine it is
			_, server, _ = strings.Cut(server, "}")
		}
		server = strings.TrimPrefix(server, "unix:")
		if filepath.IsAbs(server) {
			return server
		}
	}
	if dir := os.Getenv("PULSE_RUNTIME_PATH"); dir != "" {
		return filepath.Join(dir, "native")
	}
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = "/run/user/" + strconv.Itoa(os.Getuid())
	}
	return filepath.Join(dir, "pulse", "native")
}

// cookie proves to a PulseAudio server that we are the user. PipeWire does
// without, as does a server that is told who sends the packet (see write).
func cookie() []byte {
	paths := []string{os.Getenv("PULSE_COOKIE")}
	if config, err := os.UserConfigDir(); err == nil {
		paths = append(paths, filepath.Join(config, "pulse", "cookie"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, ".pulse-cookie"))
	}
	for _, path := range paths {
		if path == "" {
			continue
		}
		if data, err := os.ReadFile(path); err == nil && len(data) == cookieBytes {
			return data
		}
	}
	return make([]byte, cookieBytes)
}

func (c *Client) greet(name string) error {
	// Without the flags of shared memory, the sound goes through the socket.
	r, err := c.Request(CommandAuth, func(w *Writer) {
		w.U32(Version)
		key := cookie()
		w.b = binary.BigEndian.AppendUint32(append(w.b, tagArbitrary), uint32(len(key)))
		w.b = append(w.b, key...)
	})
	if err != nil {
		return err
	}
	c.version = min(Version, r.U32()&0xFFFF)
	if r.Err() != nil || c.version < oldest {
		return fmt.Errorf("pulse: the sound server is too old (%d)", c.version)
	}
	_, err = c.Request(CommandSetClientName, func(w *Writer) {
		w.Proplist(map[string]string{"application.name": name, "application.process.id": strconv.Itoa(os.Getpid())})
	})
	return err
}

// Request sends an order and returns the answer.
func (c *Client) Request(command uint32, fill func(w *Writer)) (*Reader, error) {
	return c.request(command, fill, nil, replyTime)
}

func (c *Client) request(command uint32, fill func(w *Writer), first func(r *Reader), wait time.Duration) (*Reader, error) {
	got := make(chan reply, 1)
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, ErrClosed
	}
	c.tag++
	tag := c.tag
	c.waiting[tag] = waiter{got, first}
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.waiting, tag)
		c.mu.Unlock()
	}()
	w := &Writer{}
	w.U32(command, tag)
	if fill != nil {
		fill(w)
	}
	if err := c.send(Control, w.b); err != nil {
		return nil, err
	}
	select {
	case r := <-got:
		return r.data, r.err
	case <-time.After(wait):
		return nil, fmt.Errorf("pulse: no answer to command %d", command)
	}
}

func (c *Client) send(channel uint32, payload []byte) error {
	c.writing.Lock()
	defer c.writing.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(replyTime))
	if err := write(c.conn, packet(channel, payload)); err != nil {
		return errors.Join(ErrClosed, err)
	}
	return nil
}

// WritePacket sends one packet: its length, its channel, an offset and flags that
// stay zero, then what it carries.
func WritePacket(w io.Writer, channel uint32, payload []byte) error {
	_, err := w.Write(packet(channel, payload))
	return err
}

func packet(channel uint32, payload []byte) []byte {
	out := make([]byte, 20, 20+len(payload))
	binary.BigEndian.PutUint32(out, uint32(len(payload)))
	binary.BigEndian.PutUint32(out[4:], channel)
	return append(out, payload...)
}

// ReadPacket reads one packet.
func ReadPacket(r io.Reader) (channel uint32, payload []byte, err error) {
	var head [20]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return 0, nil, err
	}
	length := binary.BigEndian.Uint32(head[:])
	if length > largest {
		return 0, nil, errMessage
	}
	payload = make([]byte, length)
	_, err = io.ReadFull(r, payload)
	return binary.BigEndian.Uint32(head[4:]), payload, err
}

func (c *Client) read() {
	defer c.Close()
	for {
		channel, payload, err := ReadPacket(c.conn)
		if err != nil {
			return
		}
		if channel != Control {
			c.mu.Lock()
			record := c.records[channel]
			c.mu.Unlock()
			if record != nil && len(payload) > 0 {
				record.add(payload)
			}
			continue
		}
		c.order(NewReader(payload))
	}
}

// order handles what the server sends on its own, and its answers.
func (c *Client) order(r *Reader) {
	command, tag := r.U32(), r.U32()
	switch command {
	case CommandReply, CommandError:
		answer := reply{data: r}
		if command == CommandError {
			answer = reply{err: Error(r.U32())}
		}
		c.mu.Lock()
		w, ok := c.waiting[tag]
		delete(c.waiting, tag)
		c.mu.Unlock()
		if ok {
			if w.first != nil && answer.data != nil {
				w.first(answer.data)
			}
			w.got <- answer
		}
	case CommandRequest:
		stream, n := r.U32(), r.U32()
		c.mu.Lock()
		p := c.playbacks[stream]
		c.mu.Unlock()
		if p != nil && r.Err() == nil {
			p.wanted(int(n))
		}
	case CommandPlaybackKilled:
		stream := r.U32()
		c.mu.Lock()
		p := c.playbacks[stream]
		c.mu.Unlock()
		if p != nil {
			p.end()
		}
	case CommandRecordKilled:
		stream := r.U32()
		c.mu.Lock()
		record := c.records[stream]
		delete(c.records, stream)
		c.mu.Unlock()
		if record != nil {
			record.end()
		}
	}
}

// Close ends the connection, and its streams with it.
func (c *Client) Close() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	waiting, playbacks, records := c.waiting, c.playbacks, c.records
	c.waiting, c.playbacks, c.records = map[uint32]waiter{}, map[uint32]*Playback{}, map[uint32]*Record{}
	c.mu.Unlock()
	_ = c.conn.Close()
	for _, w := range waiting {
		w.got <- reply{err: ErrClosed}
	}
	for _, p := range playbacks {
		p.end()
	}
	for _, r := range records {
		r.end()
	}
}
