// Package screentime remembers how long each application had the screen, day by day,
// in a file of this PC.
package screentime

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"slices"
	"sync"
	"time"

	"tivilauncher/internal/atomicfile"
)

const (
	// Week is how many days are told one by one.
	Week  = 7
	month = 30
	// kept is how many days stay in the file.
	kept   = 366
	format = time.DateOnly
)

// Usage is the time of one application, in seconds.
type Usage struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Days  []float64 `json:"days"` // the last ones, today at the end
	Month float64   `json:"month"`
}

// View is what the statistics show. It is mirrored in frontend/src/screens/stats.ts.
type View struct {
	Days  []string `json:"days"`  // as 2027-01-31, today at the end
	Total Usage    `json:"total"` // of every application
	Apps  []Usage  `json:"apps"`  // never null, the most used of the month first
	// Measured is how many of those days there was something to measure them: fewer
	// than Week at the beginning.
	Measured int `json:"measured"`
}

type content struct {
	Names map[string]string           `json:"names"`
	Days  map[string]map[string]int64 `json:"days"` // in milliseconds, by application
}

// Log counts. Its methods may be called from any goroutine.
type Log struct {
	path string
	now  func() time.Time

	mu      sync.Mutex
	data    content
	changed bool
}

// Open reads what was counted before. With an error, the log works, empty.
func Open(path string, now func() time.Time) (*Log, error) {
	l := &Log{path: path, now: now}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	} else if err == nil {
		err = json.Unmarshal(raw, &l.data)
	}
	if err != nil {
		l.data = content{}
	}
	if l.data.Names == nil {
		l.data.Names = make(map[string]string)
	}
	if l.data.Days == nil {
		l.data.Days = make(map[string]map[string]int64)
	}
	return l, err
}

// Add counts some time of today for an application.
func (l *Log) Add(id, name string, spent time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	today := l.now().Format(format)
	day := l.data.Days[today]
	if day == nil {
		day = make(map[string]int64)
		l.data.Days[today] = day
	}
	day[id] += spent.Milliseconds()
	l.data.Names[id] = name
	l.changed = true
}

// Save writes the file, if there is something new.
func (l *Log) Save() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.changed {
		return nil
	}
	l.forget()
	raw, err := json.Marshal(l.data)
	if err != nil {
		return err
	}
	if err := atomicfile.Write(l.path, raw); err != nil {
		return err
	}
	l.changed = false
	return nil
}

// forget drops the oldest days, and the names that no day has any more.
func (l *Log) forget() {
	oldest := l.now().AddDate(0, 0, 1-kept).Format(format)
	maps.DeleteFunc(l.data.Days, func(day string, _ map[string]int64) bool { return day < oldest })
	maps.DeleteFunc(l.data.Names, func(id, _ string) bool {
		for _, day := range l.data.Days {
			if _, used := day[id]; used {
				return false
			}
		}
		return true
	})
}

// View sums up the last days.
func (l *Log) View() View {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	v := View{Total: Usage{Days: make([]float64, Week)}, Apps: []Usage{}}
	first := now.Format(format)
	for day := range l.data.Days {
		first = min(first, day)
	}
	byID := make(map[string]*Usage)
	for ago := month - 1; ago >= 0; ago-- {
		date := now.AddDate(0, 0, -ago).Format(format)
		at := Week - 1 - ago
		if at >= 0 {
			v.Days = append(v.Days, date)
			if date >= first {
				v.Measured++
			}
		}
		for id, ms := range l.data.Days[date] {
			app := byID[id]
			if app == nil {
				app = &Usage{ID: id, Name: cmp.Or(l.data.Names[id], id), Days: make([]float64, Week)}
				byID[id] = app
			}
			for _, u := range []*Usage{app, &v.Total} {
				seconds := float64(ms) / 1000
				u.Month += seconds
				if at >= 0 {
					u.Days[at] += seconds
				}
			}
		}
	}
	for _, app := range byID {
		v.Apps = append(v.Apps, *app)
	}
	slices.SortFunc(v.Apps, func(a, b Usage) int {
		return cmp.Or(cmp.Compare(b.Month, a.Month), cmp.Compare(a.ID, b.ID))
	})
	return v
}
