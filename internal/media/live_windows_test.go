package media

import (
	"context"
	"os"
	"testing"
	"time"

	"tivilauncher/internal/winrt"
)

// TestLive pauses and resumes a program that is playing:
//
//	$env:MEDIA_LIVE = "C:\path\player.exe"; go test -v -run Live ./internal/media
func TestLive(t *testing.T) {
	exe := os.Getenv("MEDIA_LIVE")
	if exe == "" {
		t.Skip("set MEDIA_LIVE to the path of a program to run it")
	}
	for _, status := range []int32{statusPlaying, statusPaused} {
		if _, err := run(testContext(t), func(_, settle context.Context) (int, error) {
			return 0, eachSession(settle, status, func(session *winrt.Object) error {
				id, err := session.GetString("get_SourceAppUserModelId", slotSessionAppID)
				t.Logf("status %d: %q, matches %v", status, id, matches(id, exe))
				return err
			})
		}); err != nil {
			t.Error(err)
		}
	}
	for name, f := range map[string]func(context.Context, string) (int, error){"pause": Pause, "resume": Resume} {
		if n, err := f(testContext(t), `C:\nope\nope.exe`); n != 0 || err != nil {
			t.Errorf("%s nothing: %d, %v", name, n, err)
		}
	}
	for _, step := range []struct {
		name string
		f    func(context.Context, string) (int, error)
		want int
	}{{"pause", Pause, 1}, {"pause again", Pause, 0}, {"resume", Resume, 1}, {"resume again", Resume, 0}} {
		start := time.Now()
		n, err := step.f(testContext(t), exe)
		t.Logf("%s: %d, %v in %v", step.name, n, err, time.Since(start))
		if n != step.want || err != nil {
			t.Errorf("%s: want %d", step.name, step.want)
		}
		time.Sleep(time.Second)
	}
}
