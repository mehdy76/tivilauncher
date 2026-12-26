// Package automation uses the objects that Windows offers to scripts.
package automation

import (
	"errors"
	"runtime"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
)

// With creates an object by name, for the time of the action.
func With(name string, action func(*ole.IDispatch) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		var code *ole.OleError
		if !errors.As(err, &code) || code.Code() != uintptr(windows.S_FALSE) {
			return err
		}
	}
	defer ole.CoUninitialize()
	object, err := oleutil.CreateObject(name)
	if err != nil {
		return err
	}
	defer object.Release()
	host, err := object.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return err
	}
	defer host.Release()
	return action(host)
}
