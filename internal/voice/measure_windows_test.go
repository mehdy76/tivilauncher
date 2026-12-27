package voice

import (
	"bufio"
	"context"
	"encoding/binary"
	"flag"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

var (
	corpusDir   = flag.String("corpus", "", "folder of the sentences written by TestLiveCorpus of internal/speech")
	whisperDir  = flag.String("whisper", "", "folder of whisper-cli.exe and whisper-server.exe")
	modelPath   = flag.String("model", "", "model to measure, instead of the one of -whisper")
	threadCount = flag.Int("threads", 0, "0 for the usual number")
	voiceList   = flag.String("voices", "", "separated by commas, all of them otherwise")
	variantList = flag.String("variants", "clean,noise,quiet,room,film", "")
	engineName  = flag.String("engine", "server", "server, or cli")
	lead        = flag.Int("lead", 0, "milliseconds of silence put before the sentence")
	highPass    = flag.Bool("highpass", false, "remove what is under 100 Hz first")
	fieldList   = flag.String("fields", "", "more parameters of whisper-server: beam_size=5,…")
	hintName    = flag.String("hint", "names", "names, fixed or none")
	each        = flag.Bool("each", false, "every sentence with every voice in every variant, not one voice each")
	verbose     = flag.Bool("wrong", false, "print what is not right")
	fixNames    = flag.Bool("fix", true, "correct the names after the recognition")
)

// sample is a line of testdata/phrases.tsv.
type sample struct {
	number string
	kind   Kind
	arg    string
	names  []string
	texts  []string // the first one is what is said, the others are as good
}

func readSamples(t *testing.T) (list []sample) {
	t.Helper()
	data, err := os.ReadFile("testdata/phrases.tsv")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(data)) {
		f := strings.Split(strings.TrimRight(line, "\r\n"), "\t")
		if len(f) != 4 {
			continue
		}
		s := sample{number: fmt.Sprintf("%02d", len(list)), kind: Kind(f[0]), arg: f[1], texts: strings.Split(f[3], "|")}
		if f[2] != "" {
			s.names = strings.Split(f[2], ";")
		}
		list = append(list, s)
	}
	return list
}

// readKnown gives the applications and all the names of testdata/known.txt.
func readKnown(t *testing.T) (apps []App, names Names) {
	t.Helper()
	file, err := os.Open("testdata/known.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	ids := map[string]string{"Météo": "weather", "Actualités": "news", "Navigateur": "browser"}
	part := ""
	for lines := bufio.NewScanner(file); lines.Scan(); {
		line := lines.Text()
		switch {
		case strings.HasPrefix(line, "#"):
		case strings.HasPrefix(line, "["):
			part = line
		case part == "[apps]":
			id := ids[line]
			if id == "" {
				id = strings.ToLower(line)
			}
			apps = append(apps, App{id, line})
			names.Apps = append(names.Apps, line)
		case part == "[channels]":
			names.Channels = append(names.Channels, line)
		default:
			names.Titles = append(names.Titles, line)
		}
	}
	return apps, names
}

// tally counts what was right.
type tally struct {
	said, errors, words, orders, names, allNames int
	times                                        []time.Duration
}

func (n *tally) add(o tally) {
	n.said += o.said
	n.errors += o.errors
	n.words += o.words
	n.orders += o.orders
	n.names += o.names
	n.allNames += o.allNames
	n.times = append(n.times, o.times...)
}

func (n *tally) String() string {
	slices.Sort(n.times)
	at := func(part float64) float64 { return n.times[int(part*float64(len(n.times)-1))].Seconds() }
	percent := func(a, b int) float64 { return 100 * float64(a) / float64(max(1, b)) }
	return fmt.Sprintf("%4d said  WER %5.1f %%  right %5.1f %%  names %5.1f %%  median %.2f s  9 in 10 under %.2f s", n.said,
		percent(n.errors, n.words), percent(n.orders, n.said), percent(n.names, n.allNames), at(0.5), at(0.9))
}

// score compares what was understood with what was said.
func (s sample) score(text string, got Intent) (n tally) {
	n.said = 1
	heard := strings.Fields(normal(text))
	best := math.Inf(1)
	for _, right := range s.texts {
		want := strings.Fields(normal(right))
		if wrong := wordErrors(heard, want); float64(wrong)/float64(len(want)) < best {
			best, n.errors, n.words = float64(wrong)/float64(len(want)), wrong, len(want)
		}
	}
	whole := strings.Join(heard, "")
	for _, name := range s.names {
		n.allNames++
		if strings.Contains(whole, join(words(name), "")) {
			n.names++
		}
	}
	same := func(a, b string) bool { return join(words(a), "") == join(words(b), "") }
	right := got.Kind == s.kind
	switch s.kind {
	case Ask:
		right = right && n.names == n.allNames
	case Open, Corner, Close:
		right = right && got.App == s.arg
	case Site:
		right = right && strings.Contains(got.Text, s.arg)
	case TwitchSearch, Browse:
		right = right && same(got.Text, s.arg)
	case VolumeSet, Weather:
		right = right && strconv.Itoa(got.Number) == s.arg
	}
	if right {
		n.orders = 1
	}
	return n
}

func wordErrors(a, b []string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range a {
		diagonal := row[0]
		row[0] = i + 1
		for j := range b {
			cost := diagonal
			if a[i] != b[j] {
				cost++
			}
			diagonal = row[j+1]
			row[j+1] = min(cost, row[j]+1, row[j+1]+1)
		}
	}
	return row[len(b)]
}

// TestLiveMeasure measures the whole way from the sound to the order; see
// docs/voice.md. It fails for no wrong answer.
func TestLiveMeasure(t *testing.T) {
	if *corpusDir == "" || *whisperDir == "" {
		t.Skip("needs -corpus and -whisper")
	}
	samples := readSamples(t)
	apps, names := readKnown(t)
	voices := strings.Split(*voiceList, ",")
	if *voiceList == "" {
		voices = nil
		files, _ := filepath.Glob(filepath.Join(*corpusDir, "00-*.wav"))
		for _, f := range files {
			voices = append(voices, strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "00-"), ".wav"))
		}
	}
	recognize := measured(t, names)
	total := map[string]*tally{}
	count := func(key string, n tally) {
		if total[key] == nil {
			total[key] = &tally{}
		}
		total[key].add(n)
	}
	for v, variant := range strings.Split(*variantList, ",") {
		for i, s := range samples {
			for k, voice := range voices {
				if !*each && k != (i+v)%len(voices) {
					continue
				}
				sound := readSound(t, filepath.Join(*corpusDir, s.number+"-"+voice+".wav"))
				film := readSound(t, filepath.Join(*corpusDir, "film-"+voices[(k+1)%len(voices)]+".wav"))
				d := &detector{}
				for scene := disturb(variant, sound, film, uint64(i)); len(scene) > 0 && !d.ended(); {
					n := min(len(scene), Rate/20)
					d.add(scene[:n])
					scene = scene[n:]
				}
				text, took := "", time.Duration(0)
				if d.heard() {
					began := time.Now()
					var err error
					if text, err = recognize(t.Context(), prepared(d.speech())); err != nil {
						t.Fatal(err)
					}
					took = time.Since(began)
				}
				heard := clean(text)
				text = heard
				if *fixNames {
					text = names.Correct(text)
				}
				got := Parse(text, apps)
				n := s.score(text, got)
				n.times = []time.Duration{took}
				count("variant "+variant, n)
				count("voice "+voice, n)
				count("all", n)
				if s.kind == Ask || s.kind == TwitchSearch {
					count("group names", n)
				} else {
					count("group orders", n)
				}
				if *verbose && n.orders == 0 {
					t.Logf("%-6s %-12s %q heard %q corrected %q -> %+v", variant, voice, s.texts[0], heard, text, got)
				}
			}
		}
	}
	keys := make([]string, 0, len(total))
	for key := range total {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		t.Logf("%-20s %v", key, total[key])
	}
}

// measured gives the recognition that the flags ask for.
func measured(t *testing.T, names Names) func(context.Context, []int16) (string, error) {
	hint := ""
	switch *hintName {
	case "names":
		hint = names.Hint("fr")
	case "fixed":
		hint = prompts["fr"]
	}
	w := whisper{dir: *whisperDir, path: *modelPath, threads: *threadCount}
	if *engineName == "cli" {
		return func(ctx context.Context, sound []int16) (string, error) { return w.transcribe(ctx, sound, "fr", hint) }
	}
	s := newServer(w, time.Hour)
	t.Cleanup(s.close)
	if *fieldList != "" {
		s.more = map[string]string{}
		for _, field := range strings.Split(*fieldList, ",") {
			name, value, _ := strings.Cut(field, "=")
			s.more[name] = value
		}
	}
	_, _ = s.transcribe(t.Context(), make([]int16, Rate), "fr", hint) // loads the model
	return func(ctx context.Context, sound []int16) (string, error) { return s.transcribe(ctx, sound, "fr", hint) }
}

// prepared tries what could be done to the sound.
func prepared(sound []int16) []int16 {
	if *highPass {
		// One pole at 100 Hz.
		const keep = 0.9622
		out, last, before := make([]int16, len(sound)), 0.0, 0.0
		for i, v := range sound {
			last = keep * (last + float64(v) - before)
			before = float64(v)
			out[i] = int16(max(math.MinInt16, min(math.MaxInt16, last)))
		}
		sound = louder(out)
	}
	return append(make([]int16, *lead*Rate/1000), sound...)
}

// readSound reads a WAV file of 16 bits at any rate, as whisper wants it.
func readSound(t *testing.T, path string) []int16 {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rate, from := 0, 12
	for from+8 <= len(data) {
		name, size := string(data[from:from+4]), int(binary.LittleEndian.Uint32(data[from+4:]))
		from += 8
		if name == "fmt " {
			rate = int(binary.LittleEndian.Uint32(data[from+4:]))
		}
		if name == "data" {
			data = data[from:min(len(data), from+size)]
			break
		}
		from += size
	}
	sound := make([]float64, len(data)/2)
	for i := range sound {
		sound[i] = float64(int16(binary.LittleEndian.Uint16(data[2*i:])))
	}
	return resample(sound, rate)
}

// resample goes down to Rate, without what is above half of it.
func resample(in []float64, rate int) []int16 {
	const half = 24 // samples of the result on each side
	step := float64(rate) / Rate
	out := make([]int16, int(float64(len(in))/step))
	for i := range out {
		center := float64(i) * step
		sum, weights := 0.0, 0.0
		for j := max(0, int(center-half*step)); j <= min(len(in)-1, int(center+half*step)); j++ {
			x := (float64(j) - center) / step
			w := 0.5 + 0.5*math.Cos(math.Pi*x/half)
			if x != 0 {
				w *= math.Sin(math.Pi*x) / (math.Pi * x)
			}
			sum += w * in[j]
			weights += w
		}
		out[i] = int16(max(math.MinInt16, min(math.MaxInt16, sum/weights)))
	}
	return out
}

// disturb puts a sentence in a room: silence around it, and what a living room adds.
func disturb(variant string, sound, film []int16, seed uint64) []int16 {
	random := rand.New(rand.NewPCG(seed, 7)) //nolint:gosec // the same noise each time
	loud := loudness(sound)
	speech := make([]float64, Rate/2, Rate/2+len(sound)+2*Rate)
	for _, v := range sound {
		speech = append(speech, float64(v)/loud*0.06) // someone at a metre or two
	}
	speech = append(speech, make([]float64, 2*Rate)...)
	hiss := 0.0004
	switch variant {
	case "noise": // a fan: 10 dB under the voice
		hiss = 0.019
	case "quiet":
		for i := range speech {
			speech[i] *= 0.08
		}
	case "room":
		speech = echo(speech, random)
		hiss = 0.0015
	case "film": // 9 dB under the voice, from the first instant to the last
		around := echo(floats(film, 0.06*0.35/loudness(film)), random)
		for i := range speech {
			speech[i] += around[(i+int(seed)*Rate/3)%len(around)]
		}
		hiss = 0.0015
	}
	out := make([]int16, len(speech))
	low := 0.0
	for i := range speech {
		low = 0.9*low + 0.436*random.NormFloat64() // more of the low sounds, as a room has
		out[i] = int16(max(-1, min(1, speech[i]+hiss*low)) * math.MaxInt16)
	}
	return out
}

func floats(sound []int16, gain float64) []float64 {
	out := make([]float64, len(sound))
	for i, v := range sound {
		out[i] = float64(v) * gain
	}
	return out
}

// loudness is the level of the speech, whatever its pauses.
func loudness(sound []int16) float64 {
	var levels []float64
	for i := 0; i+frame <= len(sound); i += frame {
		levels = append(levels, rms(sound[i:i+frame])*-math.MinInt16)
	}
	slices.Sort(levels)
	return max(1, levels[len(levels)*7/10])
}

// echo is a living room that rings for half a second, as loud as the voice itself.
func echo(in []float64, random *rand.Rand) []float64 {
	const taps = 160
	type tap struct {
		late int
		gain float64
	}
	list := make([]tap, taps)
	power := 0.0
	for i := range list {
		late := 0.004 + 0.45*random.Float64()
		list[i] = tap{int(late * Rate), random.NormFloat64() * math.Exp(-6.9*late/0.5)}
		power += list[i].gain * list[i].gain
	}
	out := slices.Clone(in)
	for _, t := range list {
		gain := t.gain / math.Sqrt(power)
		for i := t.late; i < len(in); i++ {
			out[i] += gain * in[i-t.late]
		}
	}
	return out
}
