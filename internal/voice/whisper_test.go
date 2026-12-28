package voice

import (
	"encoding/binary"
	"slices"
	"testing"
)

func TestWhisperArgs(t *testing.T) {
	value := func(args []string, name string) string { return args[slices.Index(args, name)+1] }
	w := whisper{path: "ggml-x.bin"}
	short := w.args("de", "", Rate)
	if value(short, "-l") != "fr" || value(short, "-ac") != "768" || value(short, "-f") != "-" {
		t.Errorf("%q", short)
	}
	if long := w.args("en", "", 15*Rate); value(long, "-l") != "en" || value(long, "-ac") != "814" {
		t.Errorf("%q", long)
	}
	for _, prompt := range prompts {
		for _, r := range prompt {
			if r > 127 {
				t.Errorf("%q would be garbled by the code page", prompt)
			}
		}
	}
}

func TestWav(t *testing.T) {
	data := WAV([]int16{1, -2})
	if len(data) != 44+2*Rate || binary.LittleEndian.Uint32(data[4:]) != uint32(len(data)-8) ||
		binary.LittleEndian.Uint32(data[40:]) != 2*Rate || int16(binary.LittleEndian.Uint16(data[46:])) != -2 {
		t.Errorf("%d bytes, header % x", len(data), data[:44])
	}
}

func TestBounded(t *testing.T) {
	var b bounded
	for range 3 {
		if n, err := b.Write(make([]byte, maxOutput-10)); n != maxOutput-10 || err != nil {
			t.Fatal(n, err)
		}
	}
	if len(b.data) != maxOutput {
		t.Error(len(b.data))
	}
}
