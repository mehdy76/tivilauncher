package connections

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/winrt"
)

// From Windows.Devices.winmd too. The IIDs of the handlers are computed from their types,
// as the documentation of WinRT tells; those of the watcher are also in the SDK.
var (
	iidDeviceStatics    = windows.GUID{Data1: 0x493b4f34, Data2: 0xa84f, Data3: 0x45fd, Data4: [8]byte{0x91, 0x67, 0x15, 0xd1, 0xcb, 0x1b, 0xd1, 0xf9}} // IDeviceInformationStatics2
	iidDevice2          = windows.GUID{Data1: 0xf156a638, Data2: 0x7997, Data3: 0x48d9, Data4: [8]byte{0xa1, 0x0c, 0x26, 0x9d, 0x46, 0x53, 0x3f, 0x48}}
	iidPairing2         = windows.GUID{Data1: 0xf68612fd, Data2: 0x0aee, Data3: 0x4328, Data4: [8]byte{0x85, 0xcc, 0x1c, 0x74, 0x2b, 0xb1, 0x79, 0x0d}}
	iidDeviceAdded      = windows.GUID{Data1: 0x03c5a07b, Data2: 0x990c, Data3: 0x5d09, Data4: [8]byte{0xb0, 0xb8, 0x57, 0x34, 0xea, 0xa3, 0x82, 0x22}}
	iidDeviceUpdated    = windows.GUID{Data1: 0x906f1254, Data2: 0x79ad, Data3: 0x54fc, Data4: [8]byte{0x93, 0xc4, 0xcd, 0xb9, 0x9b, 0x43, 0x78, 0x99}}
	iidPairingRequested = windows.GUID{Data1: 0xfa65231f, Data2: 0x4178, Data3: 0x5de1, Data4: [8]byte{0xb2, 0xcc, 0x03, 0xe2, 0x2d, 0x77, 0x02, 0xb4}}
)

const (
	slotFindAll       = 8 // IDeviceInformationStatics2
	slotCreateWatcher = 9

	slotDeviceID      = 6 // IDeviceInformation, and IDeviceInformationUpdate for the first one
	slotDeviceName    = 7
	slotDeviceUpdate  = 12
	slotDevicePairing = 7 // IDeviceInformation2

	slotPairingCustom   = 7 // IDeviceInformationPairing2
	slotPairingUnpair   = 9
	slotCustomPair      = 6 // IDeviceInformationCustomPairing
	slotCustomRequested = 9

	slotRequestKind      = 7 // IDevicePairingRequestedEventArgs
	slotRequestPin       = 8
	slotRequestAccept    = 9
	slotRequestAcceptPin = 10
	slotRequestDeferral  = 11
	slotDeferralComplete = 6 // IDeferral

	slotPairStatus = 6 // IDevicePairingResult and IDeviceUnpairingResult

	slotWatcherAdded   = 6 // IDeviceWatcher
	slotWatcherUpdated = 8
	slotWatcherRemoved = 10
	slotWatcherStart   = 17
	slotWatcherStop    = 18
)

const kindEndpoint = 5 // DeviceInformationKind.AssociationEndpoint

// DevicePairingKinds.
const (
	pairConfirm int32 = 1 // nothing to compare: choosing the device is enough
	pairShow    int32 = 2
	pairEnter   int32 = 4
	pairMatch   int32 = 8
)

// Devices of both kinds of Bluetooth. IssueInquiry is not about the devices: it tells
// Windows whether to listen for new ones, which takes half a minute, as in the filters of
// BluetoothDevice.GetDeviceSelectorFromPairingState.
const (
	endpoints    = `(System.Devices.Aep.ProtocolId:="{e0cbf06c-cd8b-4647-bb8a-263b43f0f974}" OR System.Devices.Aep.ProtocolId:="{bb7bb05e-5972-42b5-94fc-76eaa7084d49}")`
	isTrue       = `:=System.StructuredQueryType.Boolean#True`
	isFalse      = `:=System.StructuredQueryType.Boolean#False`
	arePaired    = endpoints + ` AND (System.Devices.Aep.IsPaired` + isTrue + ` OR System.Devices.Aep.Bluetooth.IssueInquiry` + isFalse + `)`
	areConnected = endpoints + ` AND (System.Devices.Aep.IsConnected` + isTrue + ` OR System.Devices.Aep.Bluetooth.IssueInquiry` + isFalse + `)`
	areNew       = endpoints + ` AND (System.Devices.Aep.IsPaired` + isFalse + ` OR System.Devices.Aep.Bluetooth.IssueInquiry` + isTrue + `)`
)

// bluetoothRadio is the Bluetooth of this PC.
type bluetoothRadio struct {
	mu    sync.Mutex
	found map[string]*winrt.Object // by the last search, by the ID that Windows gives
}

// addressIn returns the address of a device, the end of the ID that Windows gives. A
// device that has both kinds of Bluetooth has two of these, with the same address.
func addressIn(id string) string {
	return strings.ToLower(id[strings.LastIndexByte(id, '-')+1:])
}

func isClassic(id string) bool { return !strings.HasPrefix(id, "BluetoothLE#") }

// isNamed leaves out what only tells its address: nobody could choose it.
func isNamed(name, id string) bool {
	return name != "" && !strings.Contains(strings.ToLower(name), addressIn(id))
}

// identity reads the ID and the name of an IDeviceInformation.
func identity(device *winrt.Object) (id, name string, err error) {
	if id, err = device.GetString("get_Id", slotDeviceID); err != nil {
		return "", "", err
	}
	name, err = device.GetString("get_Name", slotDeviceName)
	return id, strings.TrimSpace(name), err
}

func deviceStatics() (*winrt.Object, error) {
	return winrt.Factory("Windows.Devices.Enumeration.DeviceInformation", &iidDeviceStatics)
}

// eachDevice calls f for those that Windows already knows.
func eachDevice(ctx context.Context, filter string, f func(device *winrt.Object, id, name string) error) error {
	statics, err := deviceStatics()
	if err != nil {
		return err
	}
	defer statics.Release()
	text, err := winrt.NewString(filter)
	if err != nil {
		return err
	}
	defer winrt.DeleteString(text)
	var operation *winrt.Object
	if err := statics.Call("FindAllAsync", slotFindAll, uintptr(text), 0, kindEndpoint, uintptr(unsafe.Pointer(&operation))); err != nil {
		return err
	}
	defer operation.Release()
	devices, err := finish(ctx, operation, "FindAllAsync")
	if err != nil {
		return err
	}
	defer devices.Release()
	return devices.Each(func(device *winrt.Object) error {
		id, name, err := identity(device)
		if err != nil {
			return err
		}
		return f(device, id, name)
	})
}

func (b *bluetoothRadio) Read(ctx context.Context) (status Status, devices []Device, err error) {
	err = inRuntime(func() error {
		if status, err = radioStatus(ctx, radioBluetooth); err != nil {
			return err
		}
		if status == StatusMissing {
			return errMissing
		}
		if status != StatusOn {
			return nil
		}
		connected := make(map[string]bool)
		err := eachDevice(ctx, areConnected, func(_ *winrt.Object, id, _ string) error {
			connected[addressIn(id)] = true
			return nil
		})
		if err != nil {
			return err
		}
		return eachDevice(ctx, arePaired, func(_ *winrt.Object, id, name string) error {
			devices = add(devices, Device{ID: addressIn(id), Name: name, Connected: connected[addressIn(id)]})
			return nil
		})
	})
	slices.SortFunc(devices, byName)
	return status, devices, err
}

func byName(a, b Device) int {
	return strings.Compare(strings.ToLower(a.Name)+a.ID, strings.ToLower(b.Name)+b.ID)
}

// add keeps one line for each address.
func add(devices []Device, device Device) []Device {
	at := slices.IndexFunc(devices, func(d Device) bool { return d.ID == device.ID })
	if at < 0 {
		return append(devices, device)
	}
	if devices[at].Name == "" {
		devices[at].Name = device.Name
	}
	return devices
}

func (b *bluetoothRadio) Switch(ctx context.Context, on bool) error {
	return switchRadio(ctx, radioBluetooth, on)
}

// keep replaces what the last search has found.
func (b *bluetoothRadio) keep(found map[string]*winrt.Object) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, device := range b.found {
		device.Release()
	}
	b.found = found
}

// Search is what makes Windows listen for devices ready to be paired.
func (b *bluetoothRadio) Search(ctx context.Context, tell func([]Device)) error {
	return inRuntime(func() error {
		b.keep(make(map[string]*winrt.Object))
		statics, err := deviceStatics()
		if err != nil {
			return err
		}
		defer statics.Release()
		text, err := winrt.NewString(areNew)
		if err != nil {
			return err
		}
		defer winrt.DeleteString(text)
		var watcher *winrt.Object
		if err := statics.Call("CreateWatcher", slotCreateWatcher, uintptr(text), 0, kindEndpoint, uintptr(unsafe.Pointer(&watcher))); err != nil {
			return err
		}
		defer watcher.Release()

		// Windows calls these one at a time, but from its own threads.
		added := func(_, device *winrt.Object) {
			id, _, err := identity(device)
			if err != nil {
				return
			}
			b.mu.Lock()
			if old := b.found[id]; old != nil {
				old.Release()
			}
			device.AddRef()
			b.found[id] = device
			b.mu.Unlock()
			tell(b.list())
		}
		// The name often comes later.
		updated := func(_, update *winrt.Object) {
			id, err := update.GetString("get_Id", slotDeviceID)
			if err != nil {
				return
			}
			b.mu.Lock()
			if device := b.found[id]; device != nil {
				_ = device.Call("Update", slotDeviceUpdate, uintptr(unsafe.Pointer(update)))
			}
			b.mu.Unlock()
			tell(b.list())
		}
		removed := func(_, update *winrt.Object) {
			id, err := update.GetString("get_Id", slotDeviceID)
			if err != nil {
				return
			}
			b.mu.Lock()
			if device := b.found[id]; device != nil {
				device.Release()
				delete(b.found, id)
			}
			b.mu.Unlock()
			tell(b.list())
		}
		for _, event := range []struct {
			name string
			slot int
			iid  windows.GUID
			f    func(_, device *winrt.Object)
		}{{"add_Added", slotWatcherAdded, iidDeviceAdded, added}, {"add_Updated", slotWatcherUpdated, iidDeviceUpdated, updated}, {"add_Removed", slotWatcherRemoved, iidDeviceUpdated, removed}} {
			remove, err := watcher.Subscribe(event.name, event.slot, event.iid, event.f)
			if err != nil {
				return err
			}
			defer remove()
		}
		if err := watcher.Call("Start", slotWatcherStart); err != nil {
			return err
		}
		<-ctx.Done()
		return watcher.Call("Stop", slotWatcherStop)
	})
}

// list is what the page can show of the devices found.
func (b *bluetoothRadio) list() []Device {
	b.mu.Lock()
	defer b.mu.Unlock()
	var devices []Device
	for id, device := range b.found {
		if _, name, err := identity(device); err == nil && isNamed(name, id) {
			devices = add(devices, Device{ID: addressIn(id), Name: name})
		}
	}
	slices.SortFunc(devices, byName)
	return devices
}

// take returns a device that was found, with a reference of its own.
func (b *bluetoothRadio) take(address string) *winrt.Object {
	b.mu.Lock()
	defer b.mu.Unlock()
	var chosen *winrt.Object
	for id, device := range b.found {
		// Headphones only play music through the classic one.
		if addressIn(id) == address && (chosen == nil || isClassic(id)) {
			chosen = device
		}
	}
	if chosen != nil {
		chosen.AddRef()
	}
	return chosen
}

// pairingOf returns the IDeviceInformationPairing2 of a device.
func pairingOf(device *winrt.Object) (*winrt.Object, error) {
	more, err := device.QueryInterface(&iidDevice2)
	if err != nil {
		return nil, err
	}
	defer more.Release()
	pairing, err := more.GetObject("get_Pairing", slotDevicePairing)
	if err != nil {
		return nil, err
	}
	defer pairing.Release()
	return pairing.QueryInterface(&iidPairing2)
}

func (b *bluetoothRadio) Pair(ctx context.Context, address string, ask func(Ask, string) (string, bool)) error {
	return inRuntime(func() error {
		device := b.take(address)
		if device == nil {
			return Problem(OutOfReach)
		}
		defer device.Release()
		pairing, err := pairingOf(device)
		if err != nil {
			return err
		}
		defer pairing.Release()
		custom, err := pairing.GetObject("get_Custom", slotPairingCustom)
		if err != nil {
			return err
		}
		defer custom.Release()

		var asking sync.WaitGroup
		defer asking.Wait()
		remove, err := custom.Subscribe("add_PairingRequested", slotCustomRequested, iidPairingRequested, func(_, request *winrt.Object) {
			// Windows goes on once the deferral completes: its thread is not kept.
			deferral, err := request.GetObject("GetDeferral", slotRequestDeferral)
			if err != nil {
				return
			}
			request.AddRef()
			asking.Go(func() {
				_ = inRuntime(func() error {
					defer request.Release()
					defer deferral.Release()
					defer func() { _ = deferral.Call("Complete", slotDeferralComplete) }()
					return reply(request, ask)
				})
			})
		})
		if err != nil {
			return err
		}
		defer remove()

		var operation *winrt.Object
		const kinds = pairConfirm | pairShow | pairEnter | pairMatch
		if err := custom.Call("PairAsync", slotCustomPair, uintptr(kinds), uintptr(unsafe.Pointer(&operation))); err != nil {
			return err
		}
		defer operation.Release()
		answer, err := finish(ctx, operation, "PairAsync")
		if err != nil {
			winrt.Cancel(operation)
			return err
		}
		defer answer.Release()
		var status int32
		if err := answer.Get("get_Status", slotPairStatus, unsafe.Pointer(&status)); err != nil {
			return err
		}
		return pairingProblem(status)
	})
}

// reply does what Windows asks for during a pairing.
func reply(request *winrt.Object, ask func(Ask, string) (string, bool)) error {
	var kind int32
	if err := request.Get("get_PairingKind", slotRequestKind, unsafe.Pointer(&kind)); err != nil {
		return err
	}
	pin := ""
	if kind == pairShow || kind == pairMatch {
		var err error
		if pin, err = request.GetString("get_Pin", slotRequestPin); err != nil {
			return err
		}
	}
	accept := func() error { return request.Call("Accept", slotRequestAccept) }
	switch kind {
	case pairConfirm:
		return accept()
	case pairShow:
		ask(AskShow, pin)
		return accept()
	case pairMatch:
		if _, ok := ask(AskMatch, pin); ok {
			return accept()
		}
	case pairEnter:
		typed, ok := ask(AskEnter, "")
		if !ok {
			return nil
		}
		text, err := winrt.NewString(typed)
		if err != nil {
			return err
		}
		defer winrt.DeleteString(text)
		return request.Call("Accept", slotRequestAcceptPin, uintptr(text))
	}
	return nil // without Accept, it is refused
}

// pairingProblem words a DevicePairingResultStatus.
func pairingProblem(status int32) error {
	switch status {
	case 0, 3: // paired, already paired
		return nil
	case 1, 7: // not ready, too late
		return Problem(OutOfReach)
	case 4, 5, 8, 12, 17, 18: // refused by one or the other
		return Problem(Refused)
	case 9, 13: // a wrong code
		return Problem(WrongKey)
	case 14:
		return Problem(Cancelled)
	case 15:
		return Problem(Busy)
	}
	return Problem(Failed)
}

func (b *bluetoothRadio) Forget(ctx context.Context, address string) error {
	return inRuntime(func() error {
		var errs []error
		forgotten := false
		err := eachDevice(ctx, arePaired, func(device *winrt.Object, id, _ string) error {
			if addressIn(id) != address {
				return nil
			}
			forgotten = true
			errs = append(errs, unpair(ctx, device))
			return nil
		})
		if err == nil && !forgotten {
			return Problem(OutOfReach)
		}
		return errors.Join(append(errs, err)...)
	})
}

func unpair(ctx context.Context, device *winrt.Object) error {
	pairing, err := pairingOf(device)
	if err != nil {
		return err
	}
	defer pairing.Release()
	answer, err := result(ctx, pairing, "UnpairAsync", slotPairingUnpair)
	if err != nil {
		return err
	}
	defer answer.Release()
	var status int32
	if err := answer.Get("get_Status", slotPairStatus, unsafe.Pointer(&status)); err != nil {
		return err
	}
	switch status {
	case 0, 1: // forgotten, already forgotten
		return nil
	case 3:
		return Problem(Refused)
	}
	return Problem(Failed)
}
