package stats

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// listProcesses asks Windows for all of them in one call, without opening any.
// buffer is kept from one sample to the next.
func listProcesses(buffer *[]byte) []process {
	if len(*buffer) == 0 {
		*buffer = make([]byte, 512<<10)
	}
	for range 4 {
		var needed uint32
		err := windows.NtQuerySystemInformation(windows.SystemProcessInformation,
			unsafe.Pointer(&(*buffer)[0]), uint32(len(*buffer)), &needed)
		if errors.Is(err, windows.STATUS_INFO_LENGTH_MISMATCH) {
			*buffer = make([]byte, int(needed)+64<<10)
			continue
		}
		if err != nil {
			return nil
		}
		var list []process
		for at := uint32(0); ; {
			p := (*windows.SYSTEM_PROCESS_INFORMATION)(unsafe.Pointer(&(*buffer)[at]))
			if p.UniqueProcessID != 0 { // the idle process is the time left
				name := p.ImageName.String()
				list = append(list, process{
					id: uint32(p.UniqueProcessID), parent: uint32(p.InheritedFromUniqueProcessID), session: p.SessionID,
					name: strings.Clone(name), created: p.CreateTime, busy: p.UserTime + p.KernelTime,
					memory: uint64(p.WorkingSetPrivateSize), threads: int(p.NumberOfThreads), handles: int(p.HandleCount),
				})
			}
			if p.NextEntryOffset == 0 {
				return list
			}
			at += p.NextEntryOffset
		}
	}
	return nil
}

// judge says who we are, to tell which programs are ours to end.
type judge struct {
	session uint32
	user    *windows.SID
	windows string // folder, in lower case
}

func newJudge() judge {
	var j judge
	_ = windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &j.session)
	if user, err := windows.GetCurrentProcessToken().GetTokenUser(); err == nil {
		j.user = user.User.Sid
	}
	if dir, err := windows.GetSystemWindowsDirectory(); err == nil {
		j.windows = strings.ToLower(dir) + `\`
	}
	return j
}

// refusal says why an open process may not be ended, or "" if it may. Anything
// that cannot be checked is refused.
func (j judge) refusal(handle windows.Handle, path string) string {
	if path == "" || j.windows == "" {
		return RefusedElevated
	}
	if strings.HasPrefix(strings.ToLower(path), j.windows) {
		return RefusedSystem
	}
	var critical int32
	if r, _, _ := procCritical.Call(uintptr(handle), uintptr(unsafe.Pointer(&critical))); r == 0 || critical != 0 {
		return RefusedSystem
	}
	var token windows.Token
	if windows.OpenProcessToken(handle, windows.TOKEN_QUERY, &token) != nil {
		return RefusedElevated
	}
	defer token.Close()
	if token.IsElevated() {
		return RefusedElevated
	}
	owner, err := token.GetTokenUser()
	if err != nil || j.user == nil || !owner.User.Sid.Equals(j.user) {
		return RefusedUser
	}
	return ""
}

// seen is what is read once about a process: its file, and whether it may be ended.
type seen struct{ path, refused string }

func (j judge) look(p process) seen {
	// Services and the other users have their own sessions.
	if p.id <= 4 || p.session == 0 {
		return seen{refused: RefusedSystem}
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, p.id)
	if err != nil {
		return seen{refused: RefusedElevated}
	}
	defer windows.CloseHandle(handle)
	path := imagePath(handle)
	if p.session != j.session {
		return seen{path, RefusedUser}
	}
	return seen{path, j.refusal(handle, path)}
}

func imagePath(handle windows.Handle) string {
	buffer := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buffer))
	if windows.QueryFullProcessImageName(handle, 0, &buffer[0], &size) != nil {
		return ""
	}
	return windows.UTF16ToString(buffer[:size])
}

func created(handle windows.Handle) (string, error) {
	var start, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(handle, &start, &exit, &kernel, &user); err != nil {
		return "", err
	}
	return strconv.FormatInt(int64(start.HighDateTime)<<32|int64(start.LowDateTime), 10), nil
}

// End stops the processes of one program, if every one of them may be. Each is
// checked on the handle that ends it, with the time it started: Windows may have
// given its number to another since the list was shown.
func End(processes []ProcessID) string {
	var buffer []byte
	own := ownProcesses(listProcesses(&buffer), windows.GetCurrentProcessId())
	j := newJudge()
	var handles []windows.Handle
	defer func() {
		for _, h := range handles {
			_ = windows.CloseHandle(h)
		}
	}()
	for _, p := range processes {
		if own[p.ID] || p.ID <= 4 {
			return Refused
		}
		handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, p.ID)
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			continue // gone
		}
		if err != nil {
			return Refused
		}
		handles = append(handles, handle)
		start, err := created(handle)
		if err != nil || start != p.Created {
			handles = slices.Delete(handles, len(handles)-1, len(handles))
			_ = windows.CloseHandle(handle)
			continue // another process
		}
		var session uint32
		if windows.ProcessIdToSessionId(p.ID, &session) != nil || session != j.session {
			return Refused
		}
		if j.refusal(handle, imagePath(handle)) != "" {
			return Refused
		}
	}
	if len(handles) == 0 {
		return Gone
	}
	result := Ended
	for _, h := range handles {
		// One that stopped by itself meanwhile is not a failure.
		if err := windows.TerminateProcess(h, 1); err != nil {
			if state, _ := windows.WaitForSingleObject(h, 0); state != windows.WAIT_OBJECT_0 {
				result = Failed
			}
		}
	}
	return result
}

// description is the name that a program gives itself, such as "Google Chrome".
func description(path string) string {
	size, err := windows.GetFileVersionInfoSize(path, nil)
	if err != nil || size == 0 {
		return ""
	}
	block := make([]byte, size)
	if windows.GetFileVersionInfo(path, 0, size, unsafe.Pointer(&block[0])) != nil {
		return ""
	}
	var languages *[2]uint16
	var length uint32
	if windows.VerQueryValue(unsafe.Pointer(&block[0]), `\VarFileInfo\Translation`, unsafe.Pointer(&languages), &length) != nil || length < 4 {
		return ""
	}
	var text *uint16
	key := `\StringFileInfo\` + hex4(languages[0]) + hex4(languages[1]) + `\FileDescription`
	if windows.VerQueryValue(unsafe.Pointer(&block[0]), key, unsafe.Pointer(&text), &length) != nil || length == 0 {
		return ""
	}
	return strings.TrimSpace(windows.UTF16PtrToString(text))
}

func hex4(n uint16) string {
	s := "000" + strconv.FormatUint(uint64(n), 16)
	return s[len(s)-4:]
}
