package apps

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"tivilauncher/internal/config"
)

const (
	procThreadAttributeJobList = 0x0002000D // PROC_THREAD_ATTRIBUTE_JOB_LIST
	jobBasicAccounting         = 1          // JobObjectBasicAccountingInformation
	dwmwaCloaked               = 14
	wmClose                    = 0x0010
	gwOwner                    = 4
	swRestore                  = 9
	// minWindowSide leaves out helper windows and splash remnants.
	minWindowSide = 200
)

var (
	user32                = windows.NewLazySystemDLL("user32.dll")
	procGetWindow         = user32.NewProc("GetWindow")
	procGetWindowRect     = user32.NewProc("GetWindowRect")
	procIsIconic          = user32.NewProc("IsIconic")
	procShowWindow        = user32.NewProc("ShowWindow")
	procSetForeground     = user32.NewProc("SetForegroundWindow")
	procAttachThreadInput = user32.NewProc("AttachThreadInput")
	procPostMessage       = user32.NewProc("PostMessageW")
	procBringToTop        = user32.NewProc("BringWindowToTop")
	procGetWindowText     = user32.NewProc("GetWindowTextW")
)

type windowsSystem struct{}

func newSystem() system { return windowsSystem{} }

// exePath expands %VARIABLES%, which the configuration may use.
func exePath(app config.App) string {
	path, err := registry.ExpandString(app.Exe)
	if err != nil {
		path = app.Exe
	}
	if path = filepath.Clean(path); app.Steam() {
		return steamPath(path)
	}
	return path
}

// Installed reports whether the program of an application exists. Ours shows the views
// and the sites.
func Installed(app config.App) bool {
	return app.View != "" || app.URL != "" || windowsSystem{}.installed(app)
}

func (windowsSystem) installed(app config.App) bool {
	info, err := os.Stat(exePath(app))
	return err == nil && info.Mode().IsRegular()
}

type jobProcess struct {
	job     windows.Handle
	process windows.Handle
}

// start creates the process directly inside a job, so that no child can escape
// before it is assigned. Windows ends the job when the launcher goes away, except that
// of Steam: a game may run in it, or a download.
func (windowsSystem) start(app config.App) (_ process, err error) {
	path := exePath(app)
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, fmt.Errorf("CreateJobObject: %w", err)
	}
	defer func() {
		if err != nil {
			_ = windows.CloseHandle(job)
		}
	}()
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	if !app.Steam() {
		limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	}
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return nil, fmt.Errorf("SetInformationJobObject: %w", err)
	}

	attributes, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return nil, err
	}
	defer attributes.Delete()
	jobs := []windows.Handle{job}
	if err = attributes.Update(procThreadAttributeJobList, unsafe.Pointer(&jobs[0]), unsafe.Sizeof(jobs[0])); err != nil {
		return nil, fmt.Errorf("UpdateProcThreadAttribute: %w", err)
	}
	startup := &windows.StartupInfoEx{ProcThreadAttributeList: attributes.List()}
	startup.Cb = uint32(unsafe.Sizeof(*startup))

	commandLine, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{path}, app.Args...)))
	if err != nil {
		return nil, err
	}
	exe, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	dir, err := windows.UTF16PtrFromString(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	var info windows.ProcessInformation
	if err = windows.CreateProcess(exe, commandLine, nil, nil, false,
		windows.EXTENDED_STARTUPINFO_PRESENT, nil, dir, &startup.StartupInfo, &info); err != nil {
		return nil, fmt.Errorf("CreateProcess %s: %w", path, err)
	}
	_ = windows.CloseHandle(info.Thread)
	return &jobProcess{job: job, process: info.Process}, nil
}

func (p *jobProcess) exited() bool {
	event, err := windows.WaitForSingleObject(p.process, 0)
	return err == nil && event == windows.WAIT_OBJECT_0
}

func (p *jobProcess) kill() {
	_ = windows.TerminateJobObject(p.job, 1)
	p.close()
}

// release keeps the job open until it is empty, because closing it would end
// whatever still runs in it.
func (p *jobProcess) release() {
	go func() {
		for p.active() {
			time.Sleep(5 * time.Second)
		}
		p.close()
	}()
}

func (p *jobProcess) active() bool {
	var accounting struct {
		times          [4]int64
		pageFaults     uint32
		total          uint32
		active         uint32
		terminatedOnes uint32
	}
	err := windows.QueryInformationJobObject(p.job, jobBasicAccounting,
		uintptr(unsafe.Pointer(&accounting)), uint32(unsafe.Sizeof(accounting)), nil)
	return err == nil && accounting.active > 0
}

func (p *jobProcess) close() {
	_ = windows.CloseHandle(p.process)
	_ = windows.CloseHandle(p.job)
}

// windows.NewCallback never frees its callbacks, so there is one, which fills a
// list guarded by enumeration.
var (
	enumeration  sync.Mutex
	enumerated   []windows.HWND
	enumCallback = sync.OnceValue(func() uintptr {
		return windows.NewCallback(func(w windows.HWND, _ uintptr) uintptr {
			enumerated = append(enumerated, w)
			return 1
		})
	})
)

func topLevelWindows() []windows.HWND {
	enumeration.Lock()
	defer enumeration.Unlock()
	enumerated = nil
	_ = windows.EnumWindows(enumCallback(), nil)
	return enumerated
}

// find looks for the program's file rather than for the process it started: it
// also covers an instance opened by hand and programs that hand over.
func (windowsSystem) find(app config.App) window {
	if app.Steam() {
		return bigPicture(app)
	}
	if found := windowsOf(app, 1); len(found) > 0 {
		return window(found[0])
	}
	return 0
}

// windowsOf returns the main windows of an application, limit at most.
func windowsOf(app config.App, limit int) []windows.HWND {
	path := exePath(app)
	return windowsWhere(limit, func(image string) bool { return strings.EqualFold(image, path) })
}

// windowsWhere returns the main windows of the programs whose path is wanted.
func windowsWhere(limit int, wanted func(image string) bool) (found []windows.HWND) {
	owners := make(map[uint32]bool)
	for _, w := range topLevelWindows() {
		if !isMainWindow(w) {
			continue
		}
		var pid uint32
		if _, err := windows.GetWindowThreadProcessId(w, &pid); err != nil {
			continue
		}
		match, known := owners[pid]
		if !known {
			image, err := imagePath(pid)
			match = err == nil && wanted(image)
			owners[pid] = match
		}
		if match {
			if found = append(found, w); len(found) == limit {
				break
			}
		}
	}
	return found
}

func (windowsSystem) ask(app config.App) {
	if app.Steam() {
		stopSteam(app)
		return
	}
	for _, w := range windowsOf(app, math.MaxInt) {
		_, _, _ = procPostMessage.Call(uintptr(w), wmClose, 0, 0)
	}
}

// ownerProcess is a process that the manager did not start.
type ownerProcess struct{ handle windows.Handle } // 0 when it cannot be opened

func (s windowsSystem) owner(app config.App) process {
	var pid uint32
	if app.Steam() {
		pid = steamPID(app)
	} else if _, err := windows.GetWindowThreadProcessId(windows.HWND(s.find(app)), &pid); err != nil {
		return &ownerProcess{}
	}
	handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return &ownerProcess{}
	}
	// The identifier may belong to another program by now.
	if image, err := imageOf(handle); err != nil || !strings.EqualFold(image, exePath(app)) {
		_ = windows.CloseHandle(handle)
		return &ownerProcess{}
	}
	return &ownerProcess{handle}
}

func (p *ownerProcess) exited() bool {
	if p.handle == 0 {
		return true
	}
	event, err := windows.WaitForSingleObject(p.handle, 0)
	return err == nil && event == windows.WAIT_OBJECT_0
}

func (p *ownerProcess) kill() {
	if p.handle != 0 {
		_ = windows.TerminateProcess(p.handle, 1)
	}
	p.release()
}

func (p *ownerProcess) release() {
	if p.handle != 0 {
		_ = windows.CloseHandle(p.handle)
	}
}

func isMainWindow(w windows.HWND) bool {
	if !windows.IsWindowVisible(w) {
		return false
	}
	if owner, _, _ := procGetWindow.Call(uintptr(w), gwOwner); owner != 0 {
		return false
	}
	var cloaked uint32
	if err := windows.DwmGetWindowAttribute(w, dwmwaCloaked, unsafe.Pointer(&cloaked), 4); err == nil && cloaked != 0 {
		return false
	}
	if iconic, _, _ := procIsIconic.Call(uintptr(w)); iconic != 0 {
		return true // its rectangle is meaningless
	}
	var r windows.Rect
	ok, _, _ := procGetWindowRect.Call(uintptr(w), uintptr(unsafe.Pointer(&r)))
	return ok != 0 && r.Right-r.Left >= minWindowSide && r.Bottom-r.Top >= minWindowSide
}

func imagePath(pid uint32) (string, error) {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(process)
	return imageOf(process)
}

func imageOf(process windows.Handle) (string, error) {
	buffer := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(process, 0, &buffer[0], &size); err != nil {
		return "", err
	}
	return windows.UTF16ToString(buffer[:size]), nil
}

func (windowsSystem) focus(w window) bool { return Focus(uintptr(w)) == nil }

// Focus brings a window to the front.
func Focus(handle uintptr) error {
	// AttachThreadInput below must be undone from the same thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if iconic, _, _ := procIsIconic.Call(handle); iconic != 0 {
		_, _, _ = procShowWindow.Call(handle, swRestore)
	}
	if ok, _, _ := procSetForeground.Call(handle); ok != 0 && uintptr(windows.GetForegroundWindow()) == handle {
		return nil
	}
	// Windows only lets the foreground thread hand the foreground over, so join
	// its input queue for a moment.
	front, err := windows.GetWindowThreadProcessId(windows.GetForegroundWindow(), nil)
	self := windows.GetCurrentThreadId()
	if err == nil && front != self {
		if ok, _, _ := procAttachThreadInput.Call(uintptr(self), uintptr(front), 1); ok != 0 {
			defer func() { _, _, _ = procAttachThreadInput.Call(uintptr(self), uintptr(front), 0) }()
		}
	}
	_, _, _ = procBringToTop.Call(handle)
	_, _, _ = procSetForeground.Call(handle)
	if uintptr(windows.GetForegroundWindow()) != handle {
		return errors.New("refused by Windows: cannot change the foreground window")
	}
	return nil
}

// Foreground returns the window that has the keyboard, and the path of its program.
func Foreground() (window uintptr, exe string) {
	w := windows.GetForegroundWindow()
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(w, &pid); err != nil {
		return 0, ""
	}
	exe, _ = imagePath(pid) // empty for a program of an administrator
	return uintptr(w), exe
}

// InFront reports whether a window of this program has the foreground.
func InFront() bool {
	var pid uint32
	_, err := windows.GetWindowThreadProcessId(windows.GetForegroundWindow(), &pid)
	return err == nil && pid == windows.GetCurrentProcessId()
}
