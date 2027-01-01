package screentime

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "screentime.json")
	now := time.Date(2027, 1, 1, 21, 0, 0, 0, time.Local)
	clock := func() time.Time { return now }
	l, err := Open(path, clock)
	if err != nil {
		t.Fatal(err)
	}
	if v := l.View(); v.Measured != 1 || v.Apps == nil || len(v.Apps) != 0 || len(v.Days) != Week || v.Days[Week-1] != "2027-01-01" {
		t.Errorf("empty: %+v", v)
	}
	l.Add("youtube", "YouTube", 90*time.Minute)
	now = now.AddDate(0, 0, 1)
	l.Add("youtube", "YouTube", time.Hour)
	l.Add("twitch", "Twitch", 3*time.Hour)
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}

	if l, err = Open(path, clock); err != nil {
		t.Fatal(err)
	}
	v := l.View()
	if v.Measured != 2 || v.Total.Month != 5.5*3600 || v.Total.Days[Week-1] != 4*3600 || v.Total.Days[Week-2] != 1.5*3600 {
		t.Errorf("total: %+v", v)
	}
	if len(v.Apps) != 2 || v.Apps[0].Name != "Twitch" || v.Apps[1].Month != 2.5*3600 {
		t.Errorf("applications: %+v", v.Apps)
	}

	// Out of the week, still in the month.
	now = now.AddDate(0, 0, 10)
	if v = l.View(); v.Measured != Week || v.Total.Month != 5.5*3600 || slices.Max(v.Total.Days) != 0 {
		t.Errorf("ten days later: %+v", v)
	}
	// Forgotten.
	now = now.AddDate(2, 0, 0)
	l.Add("home", "TiviLauncher", time.Second)
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	if len(l.data.Days) != 1 || len(l.data.Names) != 1 {
		t.Errorf("kept: %+v", l.data)
	}
}

func TestBrokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "screentime.json")
	if err := os.WriteFile(path, []byte(`{"days":`), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := Open(path, time.Now)
	if err == nil {
		t.Error("a broken file was read")
	}
	l.Add("a", "A", time.Minute)
	if got := l.View().Total.Month; got != 60 {
		t.Errorf("month = %v", got)
	}
}
