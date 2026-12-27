package phone

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAFileGoesToThePhone(t *testing.T) {
	f := &fakeHost{file: filepath.Join(t.TempDir(), "Été, 2025.html")}
	if err := os.WriteFile(f.file, []byte("<script>1</script>"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := testService(t, f)
	h, with := s.handler(address), paired(s)
	got := send(h, "GET", "/file/known", "", with)
	if got.Code != 200 || got.Body.String() != "<script>1</script>" {
		t.Errorf("%d %q", got.Code, got.Body)
	}
	// Never a page of this site.
	if kind := got.Header().Get("Content-Type"); kind != "application/octet-stream" {
		t.Error(kind)
	}
	if name := got.Header().Get("Content-Disposition"); name != "attachment; filename*=UTF-8''%C3%89t%C3%A9%2C%202025.html" {
		t.Error(name)
	}
	rest := send(h, "GET", "/file/known", "", func(r *http.Request) { with(r); r.Header.Set("Range", "bytes=9-") })
	if rest.Code != 206 || rest.Body.String() != "</script>" {
		t.Errorf("the rest: %d %q", rest.Code, rest.Body)
	}
}

func TestAFileComesFromThePhone(t *testing.T) {
	f := &fakeHost{}
	s := testService(t, f)
	h, with := s.handler(address), paired(s)
	named := func(folder, name string) func(*http.Request) {
		return func(r *http.Request) {
			with(r)
			r.Header.Set("X-Folder", folder)
			r.Header.Set("X-Name", name)
			r.Header.Set("X-Modified", "1700000000000")
		}
	}
	long := strings.Repeat("x", 200_000) // more than the other requests may have
	if got := send(h, "PUT", "/file", long, named("C%3A%5CV", "%C3%A9t%C3%A9.jpg")); got.Code != 200 {
		t.Fatalf("%d %s", got.Code, got.Body)
	}
	sent := f.taken[0]
	data, _ := io.ReadAll(sent.Body)
	if sent.Folder != `C:\V` || sent.Name != "été.jpg" || sent.Size != 200_000 || string(data) != long || sent.Modified.UnixMilli() != 1_700_000_000_000 {
		t.Errorf("%q %q %d %v", sent.Folder, sent.Name, sent.Size, sent.Modified)
	}
	if got := send(h, "PUT", "/file", "x", named("%zz", "a")).Code; got != 400 {
		t.Errorf("a wrong name: %d", got)
	}
	noSize := func(r *http.Request) { named("a", "b")(r); r.ContentLength = -1 }
	if got := send(h, "PUT", "/file", "x", noSize).Code; got != 400 {
		t.Errorf("no size: %d", got)
	}
}

func TestDisconnectingThePhonesStopsAFile(t *testing.T) {
	allowed := true
	still := func() bool { return allowed }
	coming := body{strings.NewReader("abcd"), still}
	going := whilePaired{strings.NewReader("abcd"), still}
	two := make([]byte, 2)
	for name, file := range map[string]io.Reader{"coming": coming, "going": going} {
		allowed = true
		if n, err := file.Read(two); n != 2 || err != nil {
			t.Errorf("%s: %d, %v", name, n, err)
		}
		allowed = false
		if n, err := file.Read(two); n != 0 || err == nil {
			t.Errorf("%s, disconnected: %d, %v", name, n, err)
		}
	}
}
