package apps

import (
	"errors"
	"fmt"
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
	gwOwner                    = 4
	swRestore                  = 9
	monitorNearest             = 2
	swpNoActivate              = 0x0010
	swpNoZOrder                = 0x0004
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
	procSetWindowPos      = user32.NewProc("SetWindowPos")
	procMonitorFromWindow = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfo    = user32.NewProc("GetMonitorInfoW")
	procBringToTop        = user32.NewProc("BringWindowToTop")
)

type windowsSystem struct{}

func newSystem() system { return windowsSystem{} }

// exePath expands %VARIABLES%, which the configuration may use.
func exePath(app config.App) string {
	path, err := registry.ExpandString(app.Exe)
	if err != nil {
		path = app.Exe
	}
	return filepath.Clean(path)
}

// Installed reports whether the program of an application exists.
func Installed(app config.App) bool { return app.View != "" || windowsSystem{}.installed(app) }

func (windowsSystem) installed(app config.App) bool {
	info, err := os.Stat(exePath(app))
	return err == nil && info.Mode().IsRegular()
}

type jobProcess struct {
	job     windows.Handle
	process windows.Handle
}

// start creates the process directly inside a job, so that no child can escape
// before it is assigned. Windows ends the job when the launcher goes away.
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
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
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
	path := exePath(app)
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
			match = err == nil && strings.EqualFold(image, path)
			owners[pid] = match
		}
		if match {
			return window(w)
		}
	}
	return 0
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
	buffer := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(process, 0, &buffer[0], &size); err != nil {
		return "", err
	}
	return windows.UTF16ToString(buffer[:size]), nil
}

func (windowsSystem) focus(w window) bool { return Focus(uintptr(w)) == nil }

// Cover makes a borderless window fill its screen exactly. Windows only hides
// the taskbar behind such a window, and Wails centres it on the area left free
// by the taskbar, which shifts it.
func Cover(handle uintptr) error {
	monitor, _, _ := procMonitorFromWindow.Call(handle, monitorNearest)
	info := struct {
		size          uint32
		monitor, work windows.Rect
		flags         uint32
	}{}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, err := procGetMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return fmt.Errorf("GetMonitorInfo: %w", err)
	}
	r := info.monitor
	if ok, _, err := procSetWindowPos.Call(handle, 0, uintptr(r.Left), uintptr(r.Top),
		uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), swpNoActivate|swpNoZOrder); ok == 0 {
		return fmt.Errorf("SetWindowPos: %w", err)
	}
	return nil
}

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

// InFront reports whether a window of this program has the foreground.
func InFront() bool {
	var pid uint32
	_, err := windows.GetWindowThreadProcessId(windows.GetForegroundWindow(), &pid)
	return err == nil && pid == windows.GetCurrentProcessId()
}
