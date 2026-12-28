// Package stats tells what the PC is doing, for the panel that shows it. It reads
// the system directly, without starting a program and without administrator rights,
// and only while somebody looks.
//
// A value that cannot be read is absent, never 0. There is no temperature: without
// a driver or administrator rights Windows only gives that of an ACPI zone, which
// on most PCs is not that of the processor.
package stats

// Sample is one look at the PC. It is mirrored in
// frontend/src/screens/stats.ts.
type Sample struct {
	Host     string    `json:"host"`
	Uptime   int64     `json:"uptime"` // in seconds
	CPU      CPU       `json:"cpu"`
	Memory   *Memory   `json:"memory"`
	GPU      *GPU      `json:"gpu"`
	Networks []Network `json:"networks"` // the one that leads to the Internet first
	Disks    []Disk    `json:"disks"`    // the one of the system first
	Own      *Usage    `json:"own"`      // TiviLauncher, its web views included
	Programs []Program `json:"programs"`
}

// CPU is the processor. Loads are in percent, and need a second sample.
type CPU struct {
	Name     string    `json:"name"`
	Total    *float64  `json:"total"`
	Cores    []float64 `json:"cores"` // of each logical processor
	MHz      *float64  `json:"mhz"`
	Physical int       `json:"physical"` // 0 when unknown
	Logical  int       `json:"logical"`
}

// Memory is in bytes.
type Memory struct {
	Total       uint64  `json:"total"`
	Used        uint64  `json:"used"`
	Committed   *uint64 `json:"committed"`
	CommitLimit *uint64 `json:"commitLimit"`
	Cached      *uint64 `json:"cached"`
}

// GPU is the graphics card that works the most. Memory is in bytes.
type GPU struct {
	Name           string   `json:"name"`
	Load           *float64 `json:"load"`
	Dedicated      *uint64  `json:"dedicated"`
	DedicatedTotal *uint64  `json:"dedicatedTotal"`
	Shared         *uint64  `json:"shared"`
	SharedTotal    *uint64  `json:"sharedTotal"`
}

// Network is one card of the PC, or the virtual one that leads to the Internet.
// Rates are in bytes a second, the speed of the link in bits a second.
type Network struct {
	ID        string   `json:"id"` // stays when it is unplugged and back
	Name      string   `json:"name"`
	Model     string   `json:"model"`
	Type      string   `json:"type"` // "wifi", "ethernet" or "other"
	Connected bool     `json:"connected"`
	IP        string   `json:"ip"`
	Link      *uint64  `json:"link"`
	Down      *float64 `json:"down"`
	Up        *float64 `json:"up"`
}

// Disk is one disk of the PC, with all its volumes. Rates are in bytes a second.
type Disk struct {
	ID     string   `json:"id"`
	Model  string   `json:"model"`
	Drives []string `json:"drives"` // letters such as "C:", or mount points such as "/"
	Size   *uint64  `json:"size"`   // of the disk itself
	Read   *float64 `json:"read"`
	Write  *float64 `json:"write"`
	Active *float64 `json:"active"` // share of the time, in percent
	Free   *uint64  `json:"free"`   // of the volumes that have a letter
	Total  *uint64  `json:"total"`  // of the same
}

// Usage is what some processes take together.
type Usage struct {
	CPU       *float64 `json:"cpu"`
	Memory    uint64   `json:"memory"`
	Processes int      `json:"processes"`
}

// Why a program cannot be ended.
const (
	RefusedOwn      = "own"      // a part of TiviLauncher
	RefusedSystem   = "system"   // of Windows
	RefusedElevated = "elevated" // runs as administrator, or is protected
	RefusedUser     = "user"     // of somebody else
)

// Program is every process of one executable file.
type Program struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Path      string      `json:"path"`
	CPU       *float64    `json:"cpu"`
	Memory    uint64      `json:"memory"` // private working set, as the Task Manager shows
	GPU       *float64    `json:"gpu"`
	Threads   int         `json:"threads"`
	Handles   int         `json:"handles"`
	Age       int64       `json:"age"` // of its oldest process, in seconds
	Processes []ProcessID `json:"processes"`
	Refused   string      `json:"refused"` // empty when it can be ended
}

// ProcessID names one process. Windows gives its number to another one later:
// the time it started tells them apart. It is a string because a page cannot hold
// such a large number.
type ProcessID struct {
	ID      uint32 `json:"id"`
	Created string `json:"created"`
}

// Answers of End.
const (
	Ended   = ""
	Refused = "refused" // nothing was ended
	Gone    = "gone"    // it had already stopped
	Failed  = "failed"  // Windows would not
)
