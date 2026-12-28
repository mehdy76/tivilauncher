package speech

import (
	"encoding/json"
	"errors"
	"runtime"
)

// maxThreads leaves processors to the model of the assistant.
const maxThreads = 4

// The structures of c-api.h, sherpa-onnx 2.0.4, for a 64-bit processor. Only the
// model in use is filled in.
type (
	cModel struct { // SherpaOnnxOfflineTtsModelConfig
		vits        [7]uintptr // four paths, three floats, one path
		threads     int32
		debug       int32
		provider    *byte
		matcha      [7]uintptr
		kokoro      [8]uintptr
		kitten      [6]uintptr
		zipvoice    [8]uintptr
		pocket      cPocket
		supertonic  [7]uintptr
		ruleFsts    *byte // from here, SherpaOnnxOfflineTtsConfig
		sentences   int32
		ruleFars    *byte
		silenceRate float32
	}
	cPocket struct {
		flow, main, encoder, decoder, conditioner, vocabulary, scores *byte

		cache int32
	}
	cGeneration struct {
		silenceRate   float32
		speed         float32
		speaker       int32
		reference     *float32
		referenceLen  int32
		referenceRate int32
		referenceText *byte
		steps         int32
		extra         *byte
		// Phonemes and tokens, which this model does not take. Longer than what
		// the library reads, for lack of a size to give it.
		rest [16]uintptr
	}
)

// modelConfig names the files of the model; text makes a string of C.
func modelConfig(text func(string) (*byte, error)) (*cModel, error) {
	var bad error
	c := func(s string) *byte {
		p, err := text(s)
		bad = errors.Join(bad, err)
		return p
	}
	config := &cModel{
		threads: int32(min(maxThreads, runtime.NumCPU())), provider: c("cpu"), sentences: 1, silenceRate: 1,
		pocket: cPocket{
			flow: c("lm_flow.int8.onnx"), main: c("lm_main.int8.onnx"), encoder: c("encoder.onnx"),
			decoder: c("decoder.onnx"), conditioner: c("text_conditioner.onnx"),
			vocabulary: c("vocab.json"), scores: c("token_scores.json"), cache: 2,
		},
	}
	return config, bad
}

// generation is how to say a sentence in the voice of a recording.
func generation(voice sound, text func(string) (*byte, error)) (*cGeneration, error) {
	if len(voice.samples) == 0 {
		return nil, errors.New("an empty voice")
	}
	options, err := json.Marshal(map[string]any{"temperature": temperature, "seed": seed, "max_reference_audio_len": maxReference})
	if err != nil {
		return nil, err
	}
	extra, err := text(string(options))
	if err != nil {
		return nil, err
	}
	return &cGeneration{
		silenceRate: 1, speed: 1, steps: steps, extra: extra,
		reference: &voice.samples[0], referenceLen: int32(len(voice.samples)), referenceRate: int32(voice.rate),
	}, nil
}
