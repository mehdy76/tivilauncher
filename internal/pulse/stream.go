package pulse

import (
	"errors"
	"sync"
	"time"
)

// pieceSize is what one packet of sound holds at most.
const pieceSize = 32 << 10

// Playback plays mono sound of 16 bits. The server starts once it holds enough
// of it, and waits again for as much after it ran out, for a slow PC not to stop
// in the middle of a word.
type Playback struct {
	c      *Client
	stream uint32
	second int // bytes of one second

	mu      sync.Mutex
	changed *sync.Cond
	waiting []byte // not yet asked for by the server
	credit  int    // bytes that the server asks for
	trigger bool   // start once what waits is sent
	busy    bool   // a packet is being sent
	over    bool
	unheard int       // bytes written since the last Trigger
	ends    time.Time // when what was triggered should have been heard
}

// Play opens a stream on the default output, which starts after prebuffer samples.
func (c *Client) Play(rate, prebuffer int) (*Playback, error) {
	p := &Playback{c: c, second: 2 * rate}
	p.changed = sync.NewCond(&p.mu)
	var bad error
	_, err := c.request(CommandCreatePlaybackStream, func(w *Writer) {
		w.Spec(Spec{Format: S16LE, Channels: 1, Rate: uint32(rate)})
		w.Map([]byte{0}) // mono
		w.U32(Invalid)   // the default output
		w.String("")
		w.U32(Invalid) // the largest buffer
		w.Bool(false)  // not paused
		// The buffer wanted, what starts the sound, the smallest request and no
		// group of streams.
		w.U32(uint32(4*prebuffer), uint32(2*prebuffer), uint32(rate/10), 0)
		w.CVolume([]uint32{Norm})
		w.Bool(false, false, false, false, false, false, false) // how to convert, and move
		w.Bool(false, false)                                    // muted, latency
		w.Proplist(map[string]string{"media.name": "speech"})
		w.Bool(false, false)        // volume chosen, early requests
		w.Bool(false, false, false) // muted chosen, suspend
		w.Bool(false, false)        // relative volume, passthrough
		w.U8(0)                     // no list of formats
	}, func(r *Reader) {
		p.stream = r.U32()
		r.U32() // its number among what is played
		p.credit = int(r.U32())
		if bad = r.Err(); bad == nil {
			c.mu.Lock()
			c.playbacks[p.stream] = p
			c.mu.Unlock()
		}
	}, replyTime)
	if err = errors.Join(err, bad); err != nil {
		return nil, err
	}
	go p.feed()
	return p, nil
}

// Write adds samples. It never waits.
func (p *Playback) Write(pcm []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.over {
		return ErrClosed
	}
	p.waiting = append(p.waiting, pcm...)
	p.unheard += len(pcm)
	p.changed.Broadcast()
	return nil
}

// Trigger plays what was written, for lack of more to come.
func (p *Playback) Trigger() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.trigger = true
	p.schedule()
	p.changed.Broadcast()
}

// schedule adds what starts now to the time the sound takes. The lock is held.
func (p *Playback) schedule() {
	if now := time.Now(); p.ends.Before(now) {
		p.ends = now
	}
	p.ends = p.ends.Add(p.duration(p.unheard))
	p.unheard = 0
}

func (p *Playback) duration(bytes int) time.Duration {
	return time.Duration(bytes) * time.Second / time.Duration(p.second)
}

func (p *Playback) wanted(n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.credit += n
	p.changed.Broadcast()
}

func (p *Playback) end() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.over = true
	p.changed.Broadcast()
}

// feed sends what waits as the server asks for it.
func (p *Playback) feed() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for !p.over {
		n := min(len(p.waiting), p.credit, pieceSize) &^ 1 // whole samples
		switch {
		case n > 0:
			piece := p.waiting[:n]
			p.waiting, p.credit, p.busy = p.waiting[n:], p.credit-n, true
			p.mu.Unlock()
			err := p.c.send(p.stream, piece)
			p.mu.Lock()
			p.busy, p.over = false, p.over || err != nil
		case p.trigger && (len(p.waiting) < 2 || p.credit < 2):
			p.trigger, p.busy = false, true
			p.mu.Unlock()
			_, err := p.c.Request(CommandTriggerPlayback, func(w *Writer) { w.U32(p.stream) })
			p.mu.Lock()
			p.busy, p.over = false, p.over || err != nil
		default:
			p.changed.Wait()
			continue
		}
		p.changed.Broadcast()
	}
}

// Drain waits for the end of the sound.
func (p *Playback) Drain() error {
	p.mu.Lock()
	p.schedule()
	left, ends := p.duration(len(p.waiting)), p.ends
	// A server that stops asking must not hold the caller for ever.
	stuck := time.AfterFunc(left+30*time.Second, p.end)
	defer stuck.Stop()
	for !p.over && (len(p.waiting) >= 2 || p.busy) {
		p.changed.Wait()
	}
	over := p.over
	p.mu.Unlock()
	if over {
		return ErrClosed
	}
	// The server may still hold as much as its buffer.
	_, err := p.c.request(CommandDrainPlaybackStream, func(w *Writer) { w.U32(p.stream) }, nil, left+30*time.Second)
	if err != nil {
		return err
	}
	// PulseAudio answers once it has taken the last sound, which the output may
	// still be about to play: closing the stream then would cut it.
	r, err := p.c.Request(CommandGetPlaybackLatency, func(w *Writer) {
		w.U32(p.stream)
		w.Timeval(time.Now())
	})
	if err != nil {
		return err
	}
	latency := time.Duration(r.Usec()) * time.Microsecond
	time.Sleep(max(0, min(latency, time.Until(ends))))
	return r.Err()
}

// Close stops the sound.
func (p *Playback) Close() {
	p.end()
	p.c.mu.Lock()
	delete(p.c.playbacks, p.stream)
	p.c.mu.Unlock()
	_, _ = p.c.Request(CommandDeletePlaybackStream, func(w *Writer) { w.U32(p.stream) })
}

// RecordOptions says what to record.
type RecordOptions struct {
	Source   uint32 // Invalid for that of Name
	Name     string // DefaultSource when empty, with no Source
	Format   uint8
	Rate     int
	Fragment int // bytes of each piece
	// DirectOn is the number of a sink input: from the monitor of its sink, only
	// this one is then heard. Invalid for everything.
	DirectOn uint32
	Peaks    bool // each sample is the loudest of its time
}

// Record is a stream of mono sound that comes in.
type Record struct {
	c      *Client
	stream uint32
	pieces chan []byte
	done   sync.Once
	mu     sync.Mutex
	over   bool
}

// Record starts to listen.
func (c *Client) Record(o RecordOptions) (*Record, error) {
	if o.Source == Invalid && o.Name == "" {
		o.Name = DefaultSource
	}
	record := &Record{c: c, pieces: make(chan []byte, 64)}
	var bad error
	_, err := c.request(CommandCreateRecordStream, func(w *Writer) {
		w.Spec(Spec{Format: o.Format, Channels: 1, Rate: uint32(o.Rate)})
		w.Map([]byte{0}) // mono
		w.U32(o.Source)
		w.String(o.Name)
		w.U32(Invalid) // the largest buffer
		w.Bool(false)  // not paused
		w.U32(uint32(o.Fragment))
		w.Bool(false, false, false, false, false, false, false) // how to convert, and move
		w.Bool(o.Peaks, true)                                   // peaks, the latency of the pieces
		w.Proplist(map[string]string{"media.name": "microphone"})
		w.U32(o.DirectOn)
		w.Bool(false)          // early requests
		w.Bool(o.Peaks, false) // measuring must not keep the output awake
		w.U8(0)                // no list of formats
		w.CVolume([]uint32{Norm})
		w.Bool(false, false, false, false, false) // muted, chosen, chosen, relative, passthrough
	}, func(r *Reader) {
		record.stream = r.U32()
		if bad = r.Err(); bad == nil {
			c.mu.Lock()
			c.records[record.stream] = record
			c.mu.Unlock()
		}
	}, replyTime)
	if err = errors.Join(err, bad); err != nil {
		return nil, err
	}
	return record, nil
}

// Pieces gives the sound, and is closed once the stream is over.
func (r *Record) Pieces() <-chan []byte { return r.pieces }

func (r *Record) add(piece []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.over {
		return
	}
	select {
	case r.pieces <- piece:
	default: // nobody reads any more
	}
}

func (r *Record) end() {
	r.done.Do(func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.over = true
		close(r.pieces)
	})
}

// Close stops listening.
func (r *Record) Close() {
	r.c.mu.Lock()
	delete(r.c.records, r.stream)
	r.c.mu.Unlock()
	_, _ = r.c.Request(CommandDeleteRecordStream, func(w *Writer) { w.U32(r.stream) })
	r.end()
}
