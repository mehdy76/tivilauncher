package mpv

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestDemuxerOf(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"mkv":  "\x1A\x45\xDF\xA3 and more",
		"lavf": "#EXTM3U\nhttp://site/video",
		"none": "",
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := demuxerOf(path); (got == "mkv") != (name == "mkv") {
			t.Errorf("%s: %s", name, got)
		}
	}
	if demuxerOf(filepath.Join(dir, "gone")) != "lavf" {
		t.Error("a file that is not there")
	}
}

func TestStartFailure(t *testing.T) {
	if _, err := Start(filepath.Join(t.TempDir(), "mpv.exe"), 0, nil); err == nil {
		t.Error("no program, no error")
	}
	if _, err := Start(`C:\Windows\System32\whoami.exe`, 0, nil); err == nil {
		t.Error("another program, no error")
	}
}

// The tests below need the real mpv: TIVILAUNCHER_MPV is its path. They show nothing.
func realProgram(t *testing.T, told func(Event)) *Process {
	t.Helper()
	exe := os.Getenv("TIVILAUNCHER_MPV")
	if exe == "" {
		t.Skip("needs TIVILAUNCHER_MPV")
	}
	p, err := Start(exe, 0, told, "--wid=-1", "--force-window=no", "--vo=null", "--ao=null", "--media-controls=no")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

func TestRealProgram(t *testing.T) {
	changes := make(chan Event, 100)
	p := realProgram(t, func(e Event) { changes <- e })
	if err := p.Observe("volume"); err != nil {
		t.Fatal(err)
	}
	if err := p.Set("volume", 42); err != nil {
		t.Fatal(err)
	}
	var volume float64
	if err := p.Get("volume", &volume); err != nil || volume != 42 {
		t.Errorf("%v, %v", volume, err)
	}
	if err := p.Get("not-a-property", &volume); err == nil {
		t.Error("read a property that does not exist")
	}
	for timeout := time.After(5 * time.Second); ; {
		select {
		case e := <-changes:
			if e.Name != "volume" || string(e.Data) != "42.000000" && string(e.Data) != "42" && string(e.Data) != "42.0" {
				continue
			}
		case <-timeout:
			t.Fatal("not told of the change")
		}
		break
	}
	p.Close()
	<-p.Done()
	if _, err := p.Command("ignore"); err == nil {
		t.Error("an answer from an mpv that has ended")
	}
}

// Files that are lists in disguise must not reach the network.
func TestRealProgramStaysHere(t *testing.T) {
	var asked atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		http.NotFound(w, nil)
	}))
	defer server.Close()
	packets, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer packets.Close()
	ended := make(chan string, 10)
	p := realProgram(t, func(e Event) {
		if e.Event == "end-file" {
			ended <- e.Reason
		}
	})
	dir, there := t.TempDir(), server.URL+"/x"
	for name, content := range map[string]string{
		"m3u":    "#EXTM3U\n" + there + "\n",
		"hls":    "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:10\n#EXTINF:10,\n" + there + ".ts\n#EXT-X-ENDLIST\n",
		"edl":    "# mpv EDL v0\n" + there + "\n",
		"concat": "ffconcat version 1.0\nfile '" + there + "'\n",
		"pls":    "[playlist]\nFile1=" + there + "\nNumberOfEntries=1\n",
		"cue":    "FILE \"" + there + "\" WAVE\n  TRACK 01 AUDIO\n    INDEX 01 00:00:00\n",
		"sdp":    "v=0\no=- 0 0 IN IP4 127.0.0.1\ns=x\nc=IN IP4 127.0.0.1\nt=0 0\nm=video 5004 RTP/AVP 96\na=rtpmap:96 H264/90000\n",
	} {
		path := filepath.Join(dir, name+".mkv")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := p.Open(path, 0, true); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		select {
		case reason := <-ended:
			if reason != "error" {
				t.Errorf("%s: %s", name, reason)
			}
		case <-time.After(8 * time.Second):
			t.Errorf("%s: still open", name)
		}
	}
	if n := asked.Load(); n != 0 {
		t.Errorf("%d requests", n)
	}
}
