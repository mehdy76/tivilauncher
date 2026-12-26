package shell

import (
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	netapi32                 = windows.NewLazySystemDLL("netapi32.dll")
	procLocalGroupGetMembers = netapi32.NewProc("NetLocalGroupGetMembers")
	procQuerySession         = windows.NewLazySystemDLL("wtsapi32.dll").NewProc("WTSQuerySessionInformationW")
)

const (
	currentSession    = 0xFFFFFFFF // WTS_CURRENT_SESSION
	infoUserName      = 5          // WTSUserName
	maxPreferred      = 0xFFFFFFFF // MAX_PREFERRED_LENGTH
	accountIsDisabled = 0x0002     // UF_ACCOUNTDISABLE
)

type account struct {
	name string
	sid  string
}

func currentAccount() (account, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return account{}, err
	}
	name, _, _, err := user.User.Sid.LookupAccount("")
	return account{name, user.User.Sid.String()}, err
}

// sessionUser returns who is logged on. "Run as administrator" with another
// account's password makes a program run as somebody else.
func sessionUser() (string, error) {
	var buffer *uint16
	var size uint32
	if ok, _, err := procQuerySession.Call(0, currentSession, infoUserName,
		uintptr(unsafe.Pointer(&buffer)), uintptr(unsafe.Pointer(&size))); ok == 0 {
		return "", fmt.Errorf("WTSQuerySessionInformation: %w", err)
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(buffer)))
	return windows.UTF16PtrToString(buffer), nil
}

type groupMember struct { // LOCALGROUP_MEMBERS_INFO_2
	sid  *windows.SID
	kind uint32
	name *uint16
}

type userInfo struct { // USER_INFO_1
	name, password     *uint16
	passwordAge, level uint32
	home, comment      *uint16
	flags              uint32
	script             *uint16
}

// administrators returns the enabled local accounts that are administrators.
func administrators() ([]account, error) {
	group, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return nil, err
	}
	groupName, _, _, err := group.LookupAccount("") // it depends on the language
	if err != nil {
		return nil, err
	}
	var buffer *byte
	var count, total uint32
	if status, _, _ := procLocalGroupGetMembers.Call(0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(groupName))), 2,
		uintptr(unsafe.Pointer(&buffer)), maxPreferred,
		uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&total)), 0); status != 0 {
		return nil, fmt.Errorf("NetLocalGroupGetMembers: %w", windows.Errno(status))
	}
	defer func() { _ = windows.NetApiBufferFree(buffer) }()

	var enabled []account
	for _, member := range unsafe.Slice((*groupMember)(unsafe.Pointer(buffer)), count) {
		if member.kind != windows.SidTypeUser {
			continue
		}
		name := windows.UTF16PtrToString(member.name)
		name = name[strings.LastIndexByte(name, '\\')+1:]
		if isEnabled(name) {
			enabled = append(enabled, account{name, member.sid.String()})
		}
	}
	return enabled, nil
}

// isEnabled is false for an account that this PC does not manage.
func isEnabled(name string) bool {
	var buffer *byte
	if err := windows.NetUserGetInfo(nil, windows.StringToUTF16Ptr(name), 1, &buffer); err != nil {
		return false
	}
	defer func() { _ = windows.NetApiBufferFree(buffer) }()
	return (*userInfo)(unsafe.Pointer(buffer)).flags&accountIsDisabled == 0
}
