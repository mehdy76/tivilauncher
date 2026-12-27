package connections

import (
	"context"
	"unsafe"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/winrt"
)

// Interface IDs, method order and enum values were read on Windows 11 build 26300 from
// C:\Windows\System32\WinMetadata\Windows.Devices.winmd, as in internal/winrt.
var iidRadioStatics = windows.GUID{Data1: 0x5fb6a12e, Data2: 0x67cb, Data3: 0x46ae, Data4: [8]byte{0xaa, 0xe9, 0x65, 0x91, 0x9f, 0x86, 0xef, 0xf4}}

const (
	slotGetRadios     = 6 // IRadioStatics
	slotRequestAccess = 9

	slotRadioSetState = 6 // IRadio
	slotRadioState    = 9
	slotRadioKind     = 11
)

// RadioKind.
const (
	radioWiFi      int32 = 1
	radioBluetooth int32 = 3
)

// RadioState.
const (
	stateOn       int32 = 1
	stateOff      int32 = 2
	stateDisabled int32 = 3
)

const accessAllowed int32 = 1 // RadioAccessStatus

// inRuntime runs f where WinRT can be called.
func inRuntime(f func() error) error {
	if err := winrt.Load(); err != nil {
		return err
	}
	if err := winrt.KeepRuntime(); err != nil {
		return err
	}
	return winrt.InApartment(f)
}

// eachRadio calls f for those of a kind: a PC may have two.
func eachRadio(ctx context.Context, kind int32, f func(statics, radio *winrt.Object) error) error {
	statics, err := winrt.Factory("Windows.Devices.Radios.Radio", &iidRadioStatics)
	if err != nil {
		return err
	}
	defer statics.Release()
	radios, err := result(ctx, statics, "GetRadiosAsync", slotGetRadios)
	if err != nil {
		return err
	}
	defer radios.Release()
	return radios.Each(func(radio *winrt.Object) error {
		var is int32
		if err := radio.Get("get_Kind", slotRadioKind, unsafe.Pointer(&is)); err != nil || is != kind {
			return err
		}
		return f(statics, radio)
	})
}

// result waits for the object that an asynchronous method without parameters gives.
func result(ctx context.Context, o *winrt.Object, name string, slot int) (*winrt.Object, error) {
	operation, err := o.GetObject(name, slot)
	if err != nil {
		return nil, err
	}
	defer operation.Release()
	return finish(ctx, operation, name)
}

func finish(ctx context.Context, operation *winrt.Object, name string) (*winrt.Object, error) {
	var out *winrt.Object
	if err := winrt.Await(ctx, name, operation, unsafe.Pointer(&out)); err != nil {
		return nil, err
	}
	if out == nil {
		return nil, Problem(Failed)
	}
	return out, nil
}

// radioStatus is that of the radios of a kind: on if one of them is.
func radioStatus(ctx context.Context, kind int32) (Status, error) {
	var states []int32
	err := eachRadio(ctx, kind, func(_, radio *winrt.Object) error {
		var state int32
		err := radio.Get("get_State", slotRadioState, unsafe.Pointer(&state))
		states = append(states, state)
		return err
	})
	return statusOf(states), err
}

func statusOf(states []int32) Status {
	status := StatusMissing
	for _, state := range states {
		switch {
		case state == stateOn:
			return StatusOn
		case state == stateDisabled && status == StatusMissing:
			status = StatusBlocked
		case state != stateDisabled:
			status = StatusOff
		}
	}
	return status
}

func switchRadio(ctx context.Context, kind int32, on bool) error {
	wanted := stateOff
	if on {
		wanted = stateOn
	}
	return inRuntime(func() error {
		switched := false
		err := eachRadio(ctx, kind, func(statics, radio *winrt.Object) error {
			if !switched {
				// Asked once by each program, before the first change.
				err := allowed(ctx, "RequestAccessAsync", func(out **winrt.Object) error {
					return statics.Get("RequestAccessAsync", slotRequestAccess, unsafe.Pointer(out))
				})
				if err != nil {
					return err
				}
			}
			switched = true
			return allowed(ctx, "SetStateAsync", func(out **winrt.Object) error {
				return radio.Call("SetStateAsync", slotRadioSetState, uintptr(wanted), uintptr(unsafe.Pointer(out)))
			})
		})
		if err == nil && !switched {
			return Problem(Failed)
		}
		return err
	})
}

// allowed waits for the RadioAccessStatus of an operation.
func allowed(ctx context.Context, name string, start func(out **winrt.Object) error) error {
	var operation *winrt.Object
	if err := start(&operation); err != nil {
		return err
	}
	defer operation.Release()
	var access int32
	if err := winrt.Await(ctx, name, operation, unsafe.Pointer(&access)); err != nil {
		return err
	}
	if access != accessAllowed {
		return Problem(Refused)
	}
	return nil
}
