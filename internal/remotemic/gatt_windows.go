package remotemic

import (
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The flat GATT functions of Windows, from bluetoothleapis.h and bthledef.h.
// Unlike WinRT, they need no COM and little code.
var (
	bluetooth              = windows.NewLazySystemDLL("BluetoothApis.dll")
	procGetServices        = bluetooth.NewProc("BluetoothGATTGetServices")
	procGetCharacteristics = bluetooth.NewProc("BluetoothGATTGetCharacteristics")
	procGetDescriptors     = bluetooth.NewProc("BluetoothGATTGetDescriptors")
	procSetDescriptor      = bluetooth.NewProc("BluetoothGATTSetDescriptorValue")
	procSetValue           = bluetooth.NewProc("BluetoothGATTSetCharacteristicValue")
	procRegisterEvent      = bluetooth.NewProc("BluetoothGATTRegisterEvent")
	procUnregisterEvent    = bluetooth.NewProc("BluetoothGATTUnregisterEvent")

	// Each service of each paired device has an interface of this class. Its
	// path holds the UUID of the service and the identifiers of the device.
	serviceInterface = windows.GUID{Data1: 0x6e3bb679, Data2: 0x4372, Data3: 0x40c8, Data4: [8]byte{0x9e, 0xaa, 0x45, 0x09, 0xdf, 0x26, 0x0c, 0xd8}}
)

const (
	clientConfiguration  = 2 // BTH_LE_GATT_DESCRIPTOR_TYPE
	valueChanged         = 0 // BTH_LE_GATT_EVENT_TYPE
	writeWithoutResponse = 0x20

	noMoreItems = 0x80070103 // ERROR_NO_MORE_ITEMS
	notFound    = 0x80070490 // ERROR_NOT_FOUND
)

// uuid is BTH_LE_UUID: a flag, then either 16 bits or a whole GUID.
type uuid struct {
	short byte
	_     [3]byte
	value windows.GUID // its first 16 bits if short
}

func (u uuid) String() string {
	if u.short != 0 {
		return fmt.Sprintf("%04x", uint16(u.value.Data1))
	}
	return strings.ToLower(strings.Trim(u.value.String(), "{}"))
}

// service is BTH_LE_GATT_SERVICE.
type service struct {
	id     uuid
	handle uint16
}

// characteristic is BTH_LE_GATT_CHARACTERISTIC.
type characteristic struct {
	service              uint16
	id                   uuid
	handle               uint16
	valueHandle          uint16
	broadcast            byte
	read                 byte
	write                byte
	writeWithoutResponse byte
	signedWrite          byte
	notify               byte
	indicate             byte
	extended             byte
}

// descriptor is BTH_LE_GATT_DESCRIPTOR.
type descriptor struct {
	service        uint16
	characteristic uint16
	kind           uint32
	id             uuid
	handle         uint16
}

// configuration is BTH_LE_GATT_DESCRIPTOR_VALUE for a client configuration.
type configuration struct {
	kind     uint32
	id       uuid
	notify   byte
	indicate byte
	_        [46]byte // the rest of the union
	size     uint32
	data     [4]byte
}

// value is BTH_LE_GATT_CHARACTERISTIC_VALUE, with room for our commands.
type value struct {
	size uint32
	data [8]byte
}

// registration is BLUETOOTH_GATT_VALUE_CHANGED_EVENT_REGISTRATION for two.
type registration struct {
	count           uint16
	characteristics [2]characteristic
}

// changedEvent is BLUETOOTH_GATT_VALUE_CHANGED_EVENT.
type changedEvent struct {
	handle uint16
	size   uintptr
	value  *value
}

func check(name string, r uintptr) error {
	if int32(r) < 0 {
		return fmt.Errorf("%s: HRESULT 0x%08X: %w", name, uint32(r), windows.Errno(uint32(r)))
	}
	return nil
}

// list calls a function that fills a table: once for its length, then for it.
func list[T any](name string, call func(count uint16, buffer *T, actual *uint16) uintptr) ([]T, error) {
	var count uint16
	r := call(0, nil, &count)
	if uint32(r) == notFound || uint32(r) == noMoreItems || count == 0 && int32(r) >= 0 {
		return nil, nil
	}
	if count == 0 {
		return nil, check(name, r) // expected: ERROR_MORE_DATA, and a count
	}
	out := make([]T, count)
	if err := check(name, call(count, &out[0], &count)); err != nil {
		return nil, err
	}
	return out[:min(int(count), len(out))], nil
}

func services(h windows.Handle) ([]service, error) {
	return list("BluetoothGATTGetServices", func(count uint16, buffer *service, actual *uint16) uintptr {
		r, _, _ := procGetServices.Call(uintptr(h), uintptr(count), uintptr(unsafe.Pointer(buffer)), uintptr(unsafe.Pointer(actual)), 0)
		return r
	})
}

func characteristics(h windows.Handle, of *service) ([]characteristic, error) {
	return list("BluetoothGATTGetCharacteristics", func(count uint16, buffer *characteristic, actual *uint16) uintptr {
		r, _, _ := procGetCharacteristics.Call(uintptr(h), uintptr(unsafe.Pointer(of)),
			uintptr(count), uintptr(unsafe.Pointer(buffer)), uintptr(unsafe.Pointer(actual)), 0)
		return r
	})
}

func descriptors(h windows.Handle, of *characteristic) ([]descriptor, error) {
	return list("BluetoothGATTGetDescriptors", func(count uint16, buffer *descriptor, actual *uint16) uintptr {
		r, _, _ := procGetDescriptors.Call(uintptr(h), uintptr(unsafe.Pointer(of)),
			uintptr(count), uintptr(unsafe.Pointer(buffer)), uintptr(unsafe.Pointer(actual)), 0)
		return r
	})
}

// subscribe asks the device to send, or no longer send, a characteristic.
func subscribe(h windows.Handle, c *characteristic, on bool) error {
	all, err := descriptors(h, c)
	if err != nil {
		return err
	}
	for i := range all {
		d := &all[i]
		if d.kind != clientConfiguration {
			continue
		}
		v := configuration{kind: clientConfiguration, id: d.id}
		if on && c.notify != 0 {
			v.notify = 1
		} else if on {
			v.indicate = 1
		}
		r, _, _ := procSetDescriptor.Call(uintptr(h), uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(&v)), 0)
		return check("BluetoothGATTSetDescriptorValue", r)
	}
	return fmt.Errorf("%v cannot be subscribed to", c.id)
}

// openPath opens a service. Windows keeps some to itself, such as the keys.
func openPath(path string, access uint32) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	return windows.CreateFile(name, access, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
}

// servicePaths lists the services of the devices that Windows holds present,
// which a paired remote asleep may be too.
func servicePaths() ([]string, error) {
	if err := bluetooth.Load(); err != nil {
		return nil, err
	}
	return windows.CM_Get_Device_Interface_List("", &serviceInterface, windows.CM_GET_DEVICE_INTERFACE_LIST_PRESENT)
}

// isXiaomi reads the vendor in a path such as
// \\?\bthledevice#{…}_dev_vid&012717_pid&32b2_rev&…: 01 tells who gave the number.
func isXiaomi(path string) bool {
	_, after, ok := strings.Cut(strings.ToLower(path), "vid&")
	return ok && len(after) >= 6 && after[2:6] == "2717"
}
