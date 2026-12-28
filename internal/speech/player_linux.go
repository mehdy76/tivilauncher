package speech

import "tivilauncher/internal/pulse"

// ahead is what must be ready before a sentence starts, for a slow PC not to
// stop in the middle of a word.
const ahead = sampleRate * 3 / 2

// player plays pieces of sound one after the other. It serves one goroutine.
type player struct {
	client *pulse.Client
	stream *pulse.Playback
}

func openPlayer() (*player, error) {
	client, err := pulse.Dial("TiviLauncher")
	if err != nil {
		return nil, err
	}
	stream, err := client.Play(sampleRate, ahead)
	if err != nil {
		client.Close()
		return nil, err
	}
	return &player{client, stream}, nil
}

func (p *player) add(samples []float32) error {
	if len(samples) == 0 {
		return nil
	}
	return p.stream.Write(sound{samples: samples}.pcm())
}

// start plays what waits, for lack of more to come.
func (p *player) start() { p.stream.Trigger() }

// finish waits for the end of the sound.
func (p *player) finish() {
	p.start()
	_ = p.stream.Drain() // a server that is gone plays nothing more
	p.stream.Close()
	p.client.Close()
}
