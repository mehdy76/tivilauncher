package main

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/cast"
	"tivilauncher/internal/winrt"
)

// The interface IDs, the order of the methods and the values were read in
// windows.media.miracast.idl and windows.media.miracast.h of the Windows SDK 10.0.26100.
var (
	iidReceiver = windows.GUID{Data1: 0x7a315258, Data2: 0xe444, Data3: 0x51b4, Data4: [8]byte{0xaf, 0xf7, 0xb8, 0x8d, 0xaa, 0x12, 0x29, 0xe0}}

	// Those of the handlers of its events.
	iidOnConnection   = windows.GUID{Data1: 0x69d03828, Data2: 0x7a8a, Data3: 0x549a, Data4: [8]byte{0x82, 0x53, 0x78, 0x50, 0xe4, 0xdb, 0x60, 0x5a}}
	iidOnMediaSource  = windows.GUID{Data1: 0x929ec57a, Data2: 0x92cc, Data3: 0x50f8, Data4: [8]byte{0xae, 0x4a, 0xbb, 0x6a, 0x67, 0x15, 0x2e, 0x82}}
	iidOnDisconnected = windows.GUID{Data1: 0xa4964b5f, Data2: 0x147c, Data3: 0x57e3, Data4: [8]byte{0x82, 0xd0, 0xcc, 0x7d, 0xe5, 0xff, 0x2d, 0xef}}

	iidClosable = windows.GUID{Data1: 0x30d5a829, Data2: 0x7fa4, Data3: 0x4026, Data4: [8]byte{0x83, 0xbb, 0xd7, 0x5b, 0xae, 0x4e, 0xa9, 0x9e}}
)

const receiverClass = "Windows.Media.Miracast.MiracastReceiver"

// Vtable slots.
const (
	slotReceiverSettings = 6 // IMiracastReceiver
	slotReceiverApply    = 9
	slotReceiverStatus   = 11
	slotReceiverSession  = 15
	slotReceiverForget   = 17

	slotSettingsSetName          = 7 // IMiracastReceiverSettings
	slotSettingsSetAuthorization = 13
	slotSettingsSetAskKnown      = 15

	slotResultStatus = 6 // IMiracastReceiverApplySettingsResult, ...SessionStartResult

	slotStatusListening = 6 // IMiracastReceiverStatus
	slotStatusWiFi      = 7

	slotSessionOnConnection   = 6 // IMiracastReceiverSession; each remove method follows
	slotSessionOnMediaSource  = 8
	slotSessionOnDisconnected = 10
	slotSessionSetTakeover    = 13
	slotSessionSetMost        = 15
	slotSessionStart          = 16

	slotCreatedConnection = 6 // IMiracastReceiverConnectionCreatedEventArgs, ...MediaSourceCreatedEventArgs
	slotCreatedPin        = 7
	slotCreatedSource     = 7

	slotConnectionDisconnect = 6 // IMiracastReceiverConnection

	slotClose = 6 // IClosable
)

// Values of the enumerations.
const (
	noAuthorization    = 0
	pinDisplayRequired = 3 // MiracastReceiverAuthorizationMethod

	success      int32 = 0 // MiracastReceiverSessionStartStatus, ...ApplySettingsStatus
	notSupported int32 = 2

	listeningNo          int32 = 0 // MiracastReceiverListeningStatus
	listeningPolicy      int32 = 4
	listeningUnavailable int32 = 5

	wifiNotSupported int32 = 1 // MiracastReceiverWiFiStatus

	disconnectedByUser = 3 // MiracastReceiverDisconnectReason
)

// events are called one at a time, from threads of Windows.
type events struct {
	code  func(code string) // to show, for the user to type it on the device
	media func(source *winrt.Object) error
	gone  func()
}

// session is a TV that devices can see.
type session struct {
	receiver *winrt.Object
	object   *winrt.Object
	remove   []func()

	mu         sync.Mutex
	connection *winrt.Object // of the device that shows, or nil
}

// listen makes the PC visible. Without an error, close undoes it. reason is one of
// internal/cast, or empty.
func listen(name string, forget, open bool, e events) (s *session, reason string, err error) {
	s = &session{}
	defer func() {
		if err != nil {
			s.close()
		}
	}()
	if s.receiver, err = winrt.Activate(receiverClass, &iidReceiver); err != nil {
		return nil, cast.ReasonUnsupported, err
	}
	if forget {
		if err := s.receiver.Call("ClearKnownTransmitters", slotReceiverForget); err != nil {
			return nil, "", err
		}
	}
	if reason, err := s.settle(name, open); err != nil {
		return nil, reason, err
	}
	// Null: there is no view, that only applications of the Store have.
	if err := s.receiver.Call("CreateSession", slotReceiverSession, 0, uintptr(unsafe.Pointer(&s.object))); err != nil {
		return nil, "", err
	}
	if s.object == nil {
		return nil, cast.ReasonUnsupported, errors.New("no session")
	}
	// Nobody takes the place of the one that shows.
	if err := errors.Join(
		s.object.Call("put_AllowConnectionTakeover", slotSessionSetTakeover, 0),
		s.object.Call("put_MaxSimultaneousConnections", slotSessionSetMost, 1),
	); err != nil {
		return nil, "", err
	}
	if err := s.subscribe(e); err != nil {
		return nil, "", err
	}
	status, err := resultOf(s.object, "Start", slotSessionStart)
	switch {
	case err != nil:
		return nil, "", err
	case status == notSupported:
		return nil, cast.ReasonUnsupported, errors.New("the PC cannot receive Miracast")
	case status != success:
		return nil, "", fmt.Errorf("the session did not start: status %d", status)
	}
	return s, "", nil
}

// settle chooses the name and the code. The settings in use are left alone when they are
// the same: applying them disconnects.
func (s *session) settle(name string, open bool) (reason string, err error) {
	settings, err := s.receiver.GetObject("GetDefaultSettings", slotReceiverSettings)
	if err != nil {
		return "", err
	}
	defer settings.Release()
	method := uintptr(pinDisplayRequired)
	if open {
		method = noAuthorization
	}
	if err := errors.Join(
		settings.SetString("put_FriendlyName", slotSettingsSetName, name),
		settings.Call("put_AuthorizationMethod", slotSettingsSetAuthorization, method),
		settings.Call("put_RequireAuthorizationFromKnownTransmitters", slotSettingsSetAskKnown, 0),
	); err != nil {
		return "", err
	}
	status, err := resultOf(s.receiver, "DisconnectAllAndApplySettings", slotReceiverApply, uintptr(unsafe.Pointer(settings)))
	switch {
	case err != nil:
		return "", err
	case status == notSupported:
		return cast.ReasonUnsupported, errors.New("the PC cannot receive Miracast")
	case status != success:
		return "", fmt.Errorf("the settings were refused: status %d", status)
	}
	return "", nil
}

// resultOf calls a method that returns an object with a status.
func resultOf(o *winrt.Object, name string, slot int, arguments ...uintptr) (status int32, err error) {
	var result *winrt.Object
	if len(arguments) == 0 {
		err = o.Get(name, slot, unsafe.Pointer(&result))
	} else {
		err = o.Call(name, slot, arguments[0], uintptr(unsafe.Pointer(&result)))
	}
	if err != nil {
		return 0, err
	}
	if result == nil {
		return 0, fmt.Errorf("%s returned nothing", name)
	}
	defer result.Release()
	return status, result.Get(name+" status", slotResultStatus, unsafe.Pointer(&status))
}

func (s *session) subscribe(e events) error {
	for _, on := range []struct {
		name string
		slot int
		iid  windows.GUID
		do   func(arguments *winrt.Object)
	}{
		{"add_ConnectionCreated", slotSessionOnConnection, iidOnConnection, func(arguments *winrt.Object) {
			s.keep(arguments)
			// Empty for a device already known.
			if code, err := arguments.GetString("get_Pin", slotCreatedPin); err == nil && code != "" {
				e.code(code)
			}
		}},
		{"add_MediaSourceCreated", slotSessionOnMediaSource, iidOnMediaSource, func(arguments *winrt.Object) {
			s.keep(arguments)
			source, err := arguments.GetObject("get_MediaSource", slotCreatedSource)
			if err == nil {
				err = e.media(source)
				source.Release()
			}
			if err != nil {
				report(err)
				go s.disconnect()
			}
		}},
		{"add_Disconnected", slotSessionOnDisconnected, iidOnDisconnected, func(*winrt.Object) {
			s.hold(nil)
			e.gone()
		}},
	} {
		remove, err := s.object.Subscribe(on.name, on.slot, on.iid, func(_, arguments *winrt.Object) {
			if arguments != nil {
				on.do(arguments)
			}
		})
		if err != nil {
			return err
		}
		s.remove = append(s.remove, remove)
	}
	return nil
}

func (s *session) keep(arguments *winrt.Object) {
	if connection, err := arguments.GetObject("get_Connection", slotCreatedConnection); err == nil {
		s.hold(connection)
	}
}

func (s *session) hold(connection *winrt.Object) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.connection != nil {
		s.connection.Release()
	}
	s.connection = connection
}

// disconnect sends the device away. It then sees that the TV did.
func (s *session) disconnect() {
	s.mu.Lock()
	connection := s.connection
	if connection != nil {
		connection.AddRef()
	}
	s.mu.Unlock()
	if connection != nil {
		report(connection.Call("Disconnect", slotConnectionDisconnect, disconnectedByUser))
		connection.Release()
	}
}

// trouble returns why no device can see the PC, or nothing.
func (s *session) trouble() (reason string, err error) {
	status, err := s.receiver.GetObject("GetStatus", slotReceiverStatus)
	if err != nil {
		return "", err
	}
	defer status.Release()
	var listening, wifi int32
	if err := errors.Join(
		status.Get("get_ListeningStatus", slotStatusListening, unsafe.Pointer(&listening)),
		status.Get("get_WiFiStatus", slotStatusWiFi, unsafe.Pointer(&wifi)),
	); err != nil {
		return "", err
	}
	return troubleOf(listening, wifi), nil
}

func troubleOf(listening, wifi int32) string {
	switch {
	case listening == listeningPolicy:
		return cast.ReasonPolicy
	case listening == listeningUnavailable:
		return cast.ReasonBusy
	case listening == listeningNo && wifi == wifiNotSupported:
		return cast.ReasonUnsupported
	case listening == listeningNo:
		return cast.ReasonWiFi
	}
	return "" // it listens, or a device is there
}

func (s *session) close() {
	for _, remove := range s.remove {
		remove()
	}
	s.hold(nil)
	if s.object != nil {
		report(closeObject(s.object))
		s.object.Release()
	}
	if s.receiver != nil {
		s.receiver.Release()
	}
}

// closeObject ends an object that holds something of Windows.
func closeObject(o *winrt.Object) error {
	closable, err := o.QueryInterface(&iidClosable)
	if err != nil {
		return err
	}
	defer closable.Release()
	return closable.Call("Close", slotClose)
}
