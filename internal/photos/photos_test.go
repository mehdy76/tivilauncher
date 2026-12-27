package photos

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// exifBlock is a TIFF structure with an orientation and a date taken.
func exifBlock(order binary.ByteOrder, orientation int, taken string) []byte {
	var b bytes.Buffer
	b.WriteString(map[binary.ByteOrder]string{binary.LittleEndian: "II", binary.BigEndian: "MM"}[order])
	put := func(v ...any) {
		for _, x := range v {
			_ = binary.Write(&b, order, x)
		}
	}
	put(uint16(42), uint32(8))
	// Two entries, from 8 to 38: the orientation and where the EXIF ones are.
	put(uint16(2))
	put(uint16(tagOrientation), uint16(3), uint32(1), uint16(orientation), uint16(0))
	put(uint16(tagExifIFD), uint16(4), uint32(1), uint32(38))
	put(uint32(0))
	// One entry, from 38 to 56, whose text follows.
	put(uint16(1))
	put(uint16(tagOriginal), uint16(2), uint32(len(taken)+1), uint32(56))
	put(uint32(0))
	b.WriteString(taken + "\x00")
	return b.Bytes()
}

// picture is red on its left half and blue on its right one.
func picture(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{220, 20, 20, 255}
			if x >= w/2 {
				c = color.RGBA{20, 20, 220, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func jpegWith(t *testing.T, w, h, orientation int, taken string) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, picture(w, h), nil); err != nil {
		t.Fatal(err)
	}
	data := b.Bytes()
	if orientation == 0 {
		return data
	}
	segment := append([]byte("Exif\x00\x00"), exifBlock(binary.BigEndian, orientation, taken)...)
	out := []byte{0xff, 0xd8, 0xff, 0xe1, byte((len(segment) + 2) >> 8), byte(len(segment) + 2)}
	return append(append(out, segment...), data[2:]...)
}

func write(t *testing.T, path string, data []byte, mod time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mod, mod); err != nil {
		t.Fatal(err)
	}
}

func scanned(t *testing.T, folders ...string) *Library {
	t.Helper()
	l := New(slog.New(slog.DiscardHandler), t.TempDir(), folders, func() {})
	l.scan(context.Background())
	return l
}

func TestExif(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		m := parseTIFF(exifBlock(order, 6, "2024:07:14 18:30:05"))
		if want := time.Date(2024, 7, 14, 18, 30, 5, 0, time.Local); !m.taken.Equal(want) || m.orientation != 6 {
			t.Errorf("%v: %v, %d", order, m.taken, m.orientation)
		}
	}
	block := exifBlock(binary.LittleEndian, 8, "2020:01:02 03:04:05")
	webp := append([]byte("RIFF\x00\x00\x00\x00WEBPVP8 \x01\x00\x00\x00x\x00EXIF"), binary.LittleEndian.AppendUint32(nil, uint32(len(block)))...)
	pngData := append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x01IHDRxcrc0"), binary.BigEndian.AppendUint32(nil, uint32(len(block)))...)
	for name, data := range map[string][]byte{"webp": append(webp, block...), "png": append(append(pngData, "eXIf"...), block...)} {
		if m := readMeta(bytes.NewReader(data)); m.orientation != 8 || m.taken.Year() != 2020 {
			t.Errorf("%s: %v, %d", name, m.taken, m.orientation)
		}
	}
	// Broken ones tell nothing, and never make it stop.
	whole := jpegWith(t, 8, 8, 6, "2024:07:14 18:30:05")
	for n := range min(len(whole), 120) {
		readMeta(bytes.NewReader(whole[:n]))
	}
	for i := range block {
		broken := slices.Clone(block)
		broken[i] = 0xff
		parseTIFF(broken)
	}
	if m := parseTIFF([]byte("II*\x00\xff\xff\xff\xff")); m.orientation != 1 || !m.taken.IsZero() {
		t.Error(m)
	}
}

func TestAlbumsAndDates(t *testing.T) {
	root := t.TempDir()
	old, recent := time.Date(2010, 1, 1, 12, 0, 0, 0, time.Local), time.Date(2025, 1, 1, 12, 0, 0, 0, time.Local)
	// The camera says 2024, whatever the date of the file.
	write(t, filepath.Join(root, "Été", "b.JPG"), jpegWith(t, 40, 30, 1, "2024:07:14 18:30:05"), old)
	write(t, filepath.Join(root, "Été", "a.jpg"), jpegWith(t, 40, 30, 0, ""), recent)
	write(t, filepath.Join(root, "Vieux", "Sépia", "c.png"), []byte("png"), old)
	write(t, filepath.Join(root, "Vieux", "Sépia", "d.HEIC"), []byte("heic"), old)
	write(t, filepath.Join(root, "Vieux", "notes.txt"), []byte("no"), old)
	write(t, filepath.Join(root, "Vieux", "movie.mp4"), []byte("no"), old)
	write(t, filepath.Join(root, "@eaDir", "thumb.jpg"), []byte("no"), old)
	write(t, filepath.Join(root, ".hidden.jpg"), []byte("no"), old)

	l := scanned(t, root, root) // chosen twice
	state := l.State()
	if state.Status != StatusReady || state.Count != 3 || state.Skipped != 2 || len(state.Sample) != 3 || state.Busy {
		t.Fatalf("%+v", state)
	}
	albums := l.Albums()
	if len(albums) != 2 || albums[0].Name != "Été" || albums[0].Count != 2 || albums[1].Name != "Vieux / Sépia" {
		t.Fatalf("%+v", albums)
	}
	list := l.Photos(albums[0].ID)
	if list[0].Taken != "2024-07-14T18:30:05" || list[1].Taken != "2025-01-01T12:00:00" || albums[0].Cover != list[1].ID {
		t.Errorf("%+v", list)
	}
	if len(l.Photos("nothing")) != 0 {
		t.Error("an unknown album has photos")
	}
	// The next reading takes the dates from the index.
	data, err := os.ReadFile(l.index)
	if err != nil || !bytes.Contains(data, []byte("2024-07-14")) {
		t.Errorf("index: %s %v", data, err)
	}
	l.scan(context.Background())
	if again := l.Photos(albums[0].ID); !slices.Equal(again, list) || l.State().Revision <= state.Revision {
		t.Errorf("%+v", again)
	}
}

func TestStatuses(t *testing.T) {
	if s := scanned(t, filepath.Join(t.TempDir(), "gone")).State(); s.Status != StatusUnreachable {
		t.Error(s.Status)
	}
	if s := scanned(t, t.TempDir()).State(); s.Status != StatusEmpty {
		t.Error(s.Status)
	}
	if s := New(slog.New(slog.DiscardHandler), t.TempDir(), nil, func() {}).State(); s.Status != StatusUnconfigured {
		t.Error(s.Status)
	}
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "http://wails.localhost/", nil)
	r.URL.Path = path
	h.ServeHTTP(w, r)
	return w
}

func TestHandlerGivesOnlyWhatWasFound(t *testing.T) {
	dir := t.TempDir()
	root, outside := filepath.Join(dir, "photos"), filepath.Join(dir, "outside")
	now := time.Now()
	content := jpegWith(t, 800, 600, 6, "2024:07:14 18:30:05")
	write(t, filepath.Join(root, "a.jpg"), content, now)
	write(t, filepath.Join(root, "sub", "b.jpg"), content, now)
	write(t, filepath.Join(root, "secret.txt"), []byte("secret"), now)
	write(t, filepath.Join(outside, "private.jpg"), content, now)
	// Links that lead outside: a junction needs no rights, a symlink may.
	junction := filepath.Join(root, "link")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", junction, outside).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	if err := os.Symlink(filepath.Join(outside, "private.jpg"), filepath.Join(root, "symlink.jpg")); err != nil {
		t.Log("no symlink here:", err)
	}

	l := scanned(t, root)
	if n := l.State().Count; n != 2 {
		t.Fatalf("%d photos: a link was followed", n)
	}
	h := l.Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "page") }))
	if get(h, "/index.html").Body.String() != "page" {
		t.Error("the page is not served")
	}
	ids := map[string]string{}
	for id, p := range l.byID {
		ids[filepath.Base(p.path)] = id
	}
	full := get(h, "/photos/full/"+ids["a.jpg"])
	if full.Code != 200 || !bytes.Equal(full.Body.Bytes(), content) || full.Header().Get("Content-Type") != "image/jpeg" {
		t.Error(full.Code, full.Header())
	}
	for _, path := range []string{
		"/photos/full/../secret.txt", "/photos/full/..%2Fsecret.txt", "/photos/full/secret.txt",
		"/photos/full/" + filepath.Join(outside, "private.jpg"), "/photos/full/a.jpg", "/photos/other/" + ids["a.jpg"],
		"/photos/" + ids["a.jpg"], "/photos/full/" + ids["a.jpg"] + "/..", "/photos/",
	} {
		if w := get(h, path); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	// A folder replaced by a junction after the reading is not followed either.
	sub := filepath.Join(root, "sub")
	write(t, filepath.Join(outside, "b.jpg"), []byte("private"), now)
	if err := os.RemoveAll(sub); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", sub, outside).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	for _, size := range []string{"full", "small"} {
		if w := get(h, "/photos/"+size+"/"+ids["b.jpg"]); w.Code != http.StatusNotFound {
			t.Errorf("%s through a junction: %d", size, w.Code)
		}
	}
}

func TestSmallPictures(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	write(t, filepath.Join(root, "turned.jpg"), jpegWith(t, 1600, 1200, 6, "2024:07:14 18:30:05"), now)
	var p bytes.Buffer
	if err := png.Encode(&p, picture(100, 50)); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "tiny.png"), p.Bytes(), now)
	write(t, filepath.Join(root, "broken.jpg"), []byte("not a picture"), now)
	write(t, filepath.Join(root, "a.webp"), []byte("RIFF1234WEBP"), now)
	l := scanned(t, root)
	h := l.Handler(http.NotFoundHandler())
	ids := map[string]string{}
	for id, p := range l.byID {
		ids[filepath.Base(p.path)] = id
	}
	small := func(name string) image.Image {
		t.Helper()
		w := get(h, "/photos/small/"+ids[name])
		img, _, err := image.Decode(w.Body)
		if w.Code != 200 || err != nil {
			t.Fatal(name, w.Code, err)
		}
		return img
	}
	// A quarter turn clockwise: what was left is at the top.
	img := small("turned.jpg")
	if size := img.Bounds().Size(); size != image.Pt(340, 453) {
		t.Errorf("turned: %v", size)
	}
	if r, _, b, _ := img.At(170, 40).RGBA(); r < b {
		t.Error("the top is not red")
	}
	if r, _, b, _ := img.At(170, 410).RGBA(); b < r {
		t.Error("the bottom is not blue")
	}
	if size := small("tiny.png").Bounds().Size(); size != image.Pt(100, 50) {
		t.Errorf("tiny: %v", size)
	}
	// Without a small picture, the original.
	for _, name := range []string{"broken.jpg", "a.webp"} {
		if w := get(h, "/photos/small/"+ids[name]); w.Code != 200 || w.Body.Len() == 0 {
			t.Error(name, w.Code)
		}
	}
	// Kept, and made once.
	kept, err := os.ReadDir(l.cache.dir)
	if err != nil || len(kept) != 2 {
		t.Fatalf("%d kept, %v", len(kept), err)
	}
	if err := os.Remove(filepath.Join(root, "tiny.png")); err != nil {
		t.Fatal(err)
	}
	if size := small("tiny.png").Bounds().Size(); size != image.Pt(100, 50) {
		t.Error("not taken from the cache")
	}
}

func TestOrientations(t *testing.T) {
	src := picture(4, 2) // red on the left
	red := func(img *image.RGBA, x, y int) bool { return img.RGBAAt(x, y).R > 100 }
	for orientation, want := range map[int]image.Point{ // where the top left of the source goes
		1: {0, 0}, 2: {3, 0}, 3: {3, 1}, 4: {0, 1}, 5: {0, 0}, 6: {1, 0}, 7: {1, 3}, 8: {0, 3},
	} {
		marked := image.NewRGBA(src.Rect)
		marked.SetRGBA(0, 0, color.RGBA{255, 0, 0, 255})
		if out := turn(marked, orientation); !red(out, want.X, want.Y) {
			t.Errorf("orientation %d", orientation)
		}
	}
}

func TestCacheStaysSmall(t *testing.T) {
	c := &cache{dir: t.TempDir(), limit: 1000}
	for i := range 20 {
		id := strings.Repeat("a", i+1)
		if err := c.keep(id, make([]byte, 100)); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(time.Duration(i-100) * time.Hour)
		if err := os.Chtimes(c.path(id), at, at); err != nil {
			t.Fatal(err)
		}
	}
	c.sweep()
	left, err := os.ReadDir(c.dir)
	if err != nil || len(left) != 9 {
		t.Fatalf("%d left, %v", len(left), err)
	}
	if _, ok := c.load(strings.Repeat("a", 20)); !ok {
		t.Error("the latest one is gone")
	}
}

func TestGateServesTheLastFirst(t *testing.T) {
	g := &gate{free: 1}
	g.enter()
	order := make(chan int, 3)
	for i := range 3 {
		go func() {
			g.enter()
			order <- i
			g.leave()
		}()
		for waiting := 0; waiting <= i; time.Sleep(time.Millisecond) {
			g.mu.Lock()
			waiting = len(g.waiting)
			g.mu.Unlock()
		}
	}
	g.leave()
	for want := 2; want >= 0; want-- {
		if got := <-order; got != want {
			t.Errorf("got %d, want %d", got, want)
		}
	}
}

// 20,000 photos: the reading must stay reasonable, and the lists whole.
func TestManyPhotos(t *testing.T) {
	if testing.Short() {
		t.Skip("many files")
	}
	root := t.TempDir()
	content := jpegWith(t, 8, 8, 1, "2024:07:14 18:30:05")
	for i := range 20_000 {
		write(t, filepath.Join(root, fmt.Sprintf("%02d", i%40), fmt.Sprintf("%05d.jpg", i)), content, time.Now())
	}
	l := New(slog.New(slog.DiscardHandler), t.TempDir(), []string{root}, func() {})
	start := time.Now()
	l.scan(context.Background())
	first := time.Since(start)
	start = time.Now()
	l.scan(context.Background())
	t.Logf("%d photos: %v the first time, %v then", l.State().Count, first, time.Since(start))
	if l.State().Count != 20_000 {
		t.Error(l.State().Count)
	}
}
