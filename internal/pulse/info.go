package pulse

// Norm is the volume of 100 %, the end of the sliders.
const Norm = 0x10000

// Default names the output or the microphone that the user chose.
const (
	DefaultSink   = "@DEFAULT_SINK@"
	DefaultSource = "@DEFAULT_SOURCE@"
)

// Spec is the format of a sound.
type Spec struct {
	Format   uint8
	Channels uint8
	Rate     uint32
}

// The formats used here.
const (
	S16LE     = 3
	Float32LE = 5
)

// Device is an output, or a source of sound.
type Device struct {
	Index   uint32
	Name    string
	Volumes []uint32 // of each channel
	Muted   bool
	// Monitor is, for a sink, the source that hears it. For a source, it is the
	// sink that it listens to, Invalid for a microphone.
	Monitor uint32
}

// SinkInput is what one program plays.
type SinkInput struct {
	Index      uint32
	Client     uint32
	Sink       uint32
	Muted      bool
	Corked     bool // paused
	Properties map[string]string
}

// readDevice reads an output or a source, which are described alike.
func readDevice(r *Reader, version uint32) Device {
	d := Device{Index: r.U32(), Name: r.String()}
	_ = r.String() // description
	r.Spec()
	r.Map()
	r.U32() // module
	d.Volumes = r.CVolume()
	d.Muted = r.Bool()
	d.Monitor = r.U32()
	_ = r.String() // name of the monitor
	r.Usec()
	_ = r.String() // driver
	r.U32()        // flags
	r.Proplist()
	r.Usec()
	r.Volume() // base
	r.U32()    // state
	r.U32()    // steps
	r.U32()    // card
	for n := r.U32(); n > 0 && r.Err() == nil; n-- {
		_, _ = r.String(), r.String()
		r.U32()
		if version >= 24 {
			r.U32()
		}
	}
	_ = r.String() // port in use
	for n := r.U8(); n > 0 && r.Err() == nil; n-- {
		r.Format()
	}
	return d
}

func (c *Client) device(command uint32, name string) (Device, error) {
	r, err := c.Request(command, func(w *Writer) {
		w.U32(Invalid)
		w.String(name)
	})
	if err != nil {
		return Device{}, err
	}
	d := readDevice(r, c.version)
	return d, r.Err()
}

// Sink describes an output, DefaultSink among them.
func (c *Client) Sink(name string) (Device, error) { return c.device(CommandGetSinkInfo, name) }

// Source describes a source, DefaultSource among them.
func (c *Client) Source(name string) (Device, error) { return c.device(CommandGetSourceInfo, name) }

func list[T any](c *Client, command uint32, read func(r *Reader) T) ([]T, error) {
	r, err := c.Request(command, nil)
	if err != nil {
		return nil, err
	}
	var out []T
	for r.More() {
		out = append(out, read(r))
	}
	return out, r.Err()
}

// Sinks lists the outputs.
func (c *Client) Sinks() ([]Device, error) {
	return list(c, CommandGetSinkInfoList, func(r *Reader) Device { return readDevice(r, c.version) })
}

// Sources lists the sources, the monitors of the outputs included.
func (c *Client) Sources() ([]Device, error) {
	return list(c, CommandGetSourceInfoList, func(r *Reader) Device { return readDevice(r, c.version) })
}

// SinkInputs lists what programs play, paused and silent ones included.
func (c *Client) SinkInputs() ([]SinkInput, error) {
	return list(c, CommandGetSinkInputInfoList, func(r *Reader) SinkInput {
		s := SinkInput{Index: r.U32()}
		_ = r.String() // name
		r.U32()        // module
		s.Client, s.Sink = r.U32(), r.U32()
		r.Spec()
		r.Map()
		r.CVolume()
		r.Usec()
		r.Usec()
		_, _ = r.String(), r.String() // resampler, driver
		s.Muted = r.Bool()
		s.Properties = r.Proplist()
		s.Corked = r.Bool()
		r.Bool() // has a volume
		r.Bool() // which can be changed
		r.Format()
		return s
	})
}

// Clients gives the properties of each program connected, by its number.
func (c *Client) Clients() (map[uint32]map[string]string, error) {
	out := map[uint32]map[string]string{}
	_, err := list(c, CommandGetClientInfoList, func(r *Reader) struct{} {
		index := r.U32()
		_ = r.String() // name
		r.U32()        // module
		_ = r.String() // driver
		out[index] = r.Proplist()
		return struct{}{}
	})
	return out, err
}

// SetSinkVolume changes the volume of each channel of an output.
func (c *Client) SetSinkVolume(index uint32, volumes []uint32) error {
	_, err := c.Request(CommandSetSinkVolume, func(w *Writer) {
		w.U32(index)
		w.String("")
		w.CVolume(volumes)
	})
	return err
}

// SetSinkMute turns an output off, or back on.
func (c *Client) SetSinkMute(index uint32, muted bool) error {
	_, err := c.Request(CommandSetSinkMute, func(w *Writer) {
		w.U32(index)
		w.String("")
		w.Bool(muted)
	})
	return err
}

// SetSinkInputMute turns off, or back on, what one program plays.
func (c *Client) SetSinkInputMute(index uint32, muted bool) error {
	_, err := c.Request(CommandSetSinkInputMute, func(w *Writer) {
		w.U32(index)
		w.Bool(muted)
	})
	return err
}
