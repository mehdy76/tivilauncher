package winrt

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"time"
	"unsafe"
)

const pollInterval = 2 * time.Millisecond

// InApartment runs f on a thread of the multithreaded apartment, which needs
// no message loop for asynchronous operations to complete.
func InApartment(f func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	r, _, _ := procRoInitialize.Call(roInitMultithreaded)
	if err := Check("RoInitialize", r); err != nil {
		return err // a failed call must not be balanced
	}
	// S_FALSE (already initialised) counts as a reference too.
	defer func() { _, _, _ = procRoUninitialize.Call() }()
	return f()
}

// KeepRuntime makes the objects outlive the call of InApartment that made them. Without
// it, Windows unloads the code of an object with the last apartment, for the next call to
// end the program.
var KeepRuntime = sync.OnceValue(func() error {
	var cookie uintptr // never given back
	r, _, _ := procCoIncrementMTAUsage.Call(uintptr(unsafe.Pointer(&cookie)))
	return Check("CoIncrementMTAUsage", r)
})

// Await polls an IAsyncOperation, which spares implementing a COM callback in
// Go, then stores its result in out. The caller keeps ownership of operation:
// releasing it while it is still running is safe, it holds its own references.
func Await(ctx context.Context, name string, operation *Object, out unsafe.Pointer) error {
	info, err := operation.QueryInterface(&iidAsyncInfo)
	if err != nil {
		return err
	}
	defer info.Release()
	for {
		var status int32
		if err := info.Get("IAsyncInfo.get_Status", slotAsyncInfoStatus, unsafe.Pointer(&status)); err != nil {
			return err
		}
		switch status {
		case asyncCompleted:
			return operation.Get(name, slotOperationGetResults, out)
		case asyncCanceled:
			return fmt.Errorf("%s was cancelled by Windows", name)
		case asyncStarted:
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			time.Sleep(pollInterval)
		default:
			var code int32
			if err := info.Get("IAsyncInfo.get_ErrorCode", slotAsyncInfoErrorCode, unsafe.Pointer(&code)); err != nil {
				return err
			}
			if err := Check(name, uintptr(uint32(code))); err != nil {
				return err
			}
			return fmt.Errorf("%s failed with status %d", name, status)
		}
	}
}

// Cancel asks an asynchronous operation to stop. It may still succeed.
func Cancel(operation *Object) {
	info, err := operation.QueryInterface(&iidAsyncInfo)
	if err != nil {
		return
	}
	defer info.Release()
	_ = info.Call("IAsyncInfo.Cancel", slotAsyncInfoCancel)
}
