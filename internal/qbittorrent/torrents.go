package qbittorrent

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// maxTorrents bounds what the page gets: some people keep thousands.
const maxTorrents = 200

// Status is what a torrent is doing.
type Status string

// The states there are. The page translates them.
const (
	Downloading Status = "downloading"
	Metadata    Status = "metadata" // looking for what the magnet link is
	Stalled     Status = "stalled"  // nobody sends it
	Queued      Status = "queued"
	Checking    Status = "checking"
	Moving      Status = "moving"
	Paused      Status = "paused"  // before its end
	Seeding     Status = "seeding" // finished, and shared
	Done        Status = "done"    // finished, and stopped
	Problem     Status = "error"
	Missing     Status = "missing" // its files are gone
	Unknown     Status = "unknown"
)

// statuses are the words of the API. Version 5 says stopped for paused.
var statuses = map[string]Status{
	"error": Problem, "missingFiles": Missing, "moving": Moving,
	"downloading": Downloading, "forcedDL": Downloading, "metaDL": Metadata, "forcedMetaDL": Metadata,
	"stalledDL": Stalled, "queuedDL": Queued, "pausedDL": Paused, "stoppedDL": Paused,
	"uploading": Seeding, "forcedUP": Seeding, "stalledUP": Seeding, "queuedUP": Seeding,
	"pausedUP": Done, "stoppedUP": Done,
	"allocating": Checking, "checkingDL": Checking, "checkingUP": Checking, "checkingResumeData": Checking, "queuedForChecking": Checking,
}

// Torrent is a download, finished or not.
type Torrent struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	State    Status  `json:"state"`
	Progress float64 `json:"progress"` // 0 to 1
	Size     int64   `json:"size"`
	Done     int64   `json:"done"`
	Down     int64   `json:"down"` // bytes per second
	Up       int64   `json:"up"`
	ETA      *int64  `json:"eta"` // in seconds, null when unknown
	Seeds    int     `json:"seeds"`
	Peers    int     `json:"peers"`
	Ratio    float64 `json:"ratio"` // 0 when nothing was downloaded
	Category string  `json:"category"`
	Added    *string `json:"added"` // RFC 3339
	Finished *string `json:"finished"`
	Folder   string  `json:"folder"`
}

// torrent is one as the API gives it. Any number may be written as a decimal one.
type torrent struct {
	Hash         string  `json:"hash"`
	Name         string  `json:"name"`
	State        string  `json:"state"`
	Progress     float64 `json:"progress"`
	Size         float64 `json:"size"`
	Completed    float64 `json:"completed"`
	DlSpeed      float64 `json:"dlspeed"`
	UpSpeed      float64 `json:"upspeed"`
	ETA          float64 `json:"eta"`
	Seeds        float64 `json:"num_seeds"`
	Leechs       float64 `json:"num_leechs"`
	Ratio        float64 `json:"ratio"`
	Category     string  `json:"category"`
	AddedOn      float64 `json:"added_on"`
	CompletionOn float64 `json:"completion_on"`
	SavePath     string  `json:"save_path"`
}

// noETA is what qBittorrent says when it does not know.
const noETA = 8640000

// finished tells whether everything that is wanted is there. A check starts its
// progress again, and so the state goes first.
func (t torrent) finished() bool {
	switch {
	case strings.HasSuffix(t.State, "UP") || t.State == "uploading":
		return true
	case strings.HasSuffix(t.State, "DL") || t.State == "downloading":
		return false
	}
	return t.Progress >= 1
}

func (t torrent) shown() Torrent {
	out := Torrent{
		ID: t.Hash, Name: t.Name, State: cmp.Or(statuses[t.State], Unknown),
		Progress: min(max(t.Progress, 0), 1), Size: count(t.Size), Done: count(t.Completed),
		Down: count(t.DlSpeed), Up: count(t.UpSpeed), Seeds: int(count(t.Seeds)), Peers: int(count(t.Leechs)),
		Ratio: max(t.Ratio, 0), Category: t.Category, Added: date(t.AddedOn), Finished: date(t.CompletionOn), Folder: t.SavePath,
	}
	// Once finished, it is the time left to share.
	if !t.finished() && t.ETA >= 0 && t.ETA < noETA {
		eta := int64(t.ETA)
		out.ETA = &eta
	}
	return out
}

func count(n float64) int64 { return int64(max(n, 0)) }

// date reads a time in seconds. Without one, versions say 0, -1 or 2³²-1.
func date(seconds float64) *string {
	if seconds <= 0 || seconds >= 1<<32-1 {
		return nil
	}
	text := time.Unix(int64(seconds), 0).UTC().Format(time.RFC3339)
	return &text
}

// choose returns what to show: those that are not finished, then the others, each
// the latest first. The order does not depend on what they are doing, which changes
// all the time. When there are too many, those that wait go before those that work.
func choose(list []torrent) []Torrent {
	const (
		working = iota
		waiting
		finished
	)
	rank := func(t torrent) int {
		switch {
		case t.finished():
			return finished
		case statuses[t.State] == Paused || statuses[t.State] == Queued:
			return waiting
		}
		return working
	}
	latest := func(a, b torrent) int {
		when := func(t torrent) float64 {
			if t.finished() && date(t.CompletionOn) != nil {
				return t.CompletionOn
			}
			return t.AddedOn
		}
		return cmp.Or(cmp.Compare(when(b), when(a)), cmp.Compare(a.Hash, b.Hash))
	}
	list = slices.Clone(list)
	slices.SortFunc(list, func(a, b torrent) int { return cmp.Or(rank(a)-rank(b), latest(a, b)) })
	list = list[:min(len(list), maxTorrents)]
	slices.SortFunc(list, func(a, b torrent) int { return cmp.Or(rank(a)/finished-rank(b)/finished, latest(a, b)) })
	out := make([]Torrent, 0, len(list)) // never null for the page
	for _, t := range list {
		out = append(out, t.shown())
	}
	return out
}
