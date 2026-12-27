package connections

import (
	"cmp"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Structures and values are those of wlanapi.h and windot11.h.
var (
	wlanapi                  = windows.NewLazySystemDLL("wlanapi.dll")
	procOpenHandle           = wlanapi.NewProc("WlanOpenHandle")
	procCloseHandle          = wlanapi.NewProc("WlanCloseHandle")
	procFreeMemory           = wlanapi.NewProc("WlanFreeMemory")
	procEnumInterfaces       = wlanapi.NewProc("WlanEnumInterfaces")
	procQueryInterface       = wlanapi.NewProc("WlanQueryInterface")
	procScan                 = wlanapi.NewProc("WlanScan")
	procAvailableNetworkList = wlanapi.NewProc("WlanGetAvailableNetworkList")
	procProfileList          = wlanapi.NewProc("WlanGetProfileList")
	procGetProfile           = wlanapi.NewProc("WlanGetProfile")
	procSetProfile           = wlanapi.NewProc("WlanSetProfile")
	procDeleteProfile        = wlanapi.NewProc("WlanDeleteProfile")
	procConnect              = wlanapi.NewProc("WlanConnect")
	procDisconnect           = wlanapi.NewProc("WlanDisconnect")
	procRegisterNotification = wlanapi.NewProc("WlanRegisterNotification")
)

const (
	wlanVersion = 2

	interfaceConnected = 1

	opcodeRadioState = 4
	radioOff         = 2

	bssInfrastructure = 1

	networkConnected = 1

	profileUser = 2

	sourceACM         = 8
	codeConnected     = 10 // or given up, with a reason
	codeAttemptFailed = 11
)

type wlanInterface struct {
	guid  windows.GUID
	_     [256]uint16 // description
	state uint32
}

type wlanSSID struct {
	length uint32
	bytes  [32]byte
}

func (s *wlanSSID) value() []byte { return s.bytes[:min(s.length, 32)] }

type wlanNetwork struct {
	profile [256]uint16
	ssid    wlanSSID
	bssType uint32
	_       uint32    // bssids
	_       int32     // connectable
	_       uint32    // reason
	_       uint32    // phyTypes
	_       [8]uint32 // phys
	_       int32     // morePhys
	signal  uint32
	_       int32 // secured
	auth    uint32
	cipher  uint32
	flags   uint32
	_       uint32 // reservedDouble
}

type wlanProfile struct {
	name [256]uint16
	_    uint32 // flags
}

type wlanRadios struct {
	count uint32
	phys  [64]struct{ index, software, hardware uint32 }
}

type wlanParameters struct {
	mode    uint32 // 0: with a profile
	profile *uint16
	ssid    *wlanSSID
	bssids  uintptr
	bssType uint32
	flags   uint32
}

type wlanNotification struct {
	source, code uint32
	_            windows.GUID // guid
	size         uint32
	data         *wlanConnection
}

type wlanConnection struct {
	_       uint32 // mode
	profile [256]uint16
	_       wlanSSID // ssid
	_       uint32   // bssType
	_       int32    // secured
	reason  uint32
	flags   uint32
}

// wlanCard is the Wi-Fi card of the PC, or the one in use when there are several.
type wlanCard struct {
	mu      sync.Mutex
	handle  windows.Handle
	guid    windows.GUID
	known   map[string]wlanEntry // by the ID of the networks, when last read
	current string               // profile in use, "" when unknown

	// Not mu, which is held while the session closes: Windows then waits for the callback.
	waiting sync.Mutex
	outcome chan wlanOutcome // while a connection is awaited
}

type wlanEntry struct {
	ssid         []byte
	profile      string
	auth, cipher uint32
}

type wlanOutcome struct {
	profile string
	final   bool
	reason  uint32
}

func wlanError(name string, r uintptr) error {
	if r == 0 {
		return nil
	}
	return fmt.Errorf("%s: %w", name, windows.Errno(uint32(r)))
}

func denied(err error) bool { return errors.Is(err, windows.ERROR_ACCESS_DENIED) }

// wlanItems reads a list of wlanapi: a count, an index, then the items. It is copied, for
// the memory to be given back.
func wlanItems[T any](list *[2]uint32) []T {
	defer func() { _, _, _ = procFreeMemory.Call(uintptr(unsafe.Pointer(list))) }()
	if list[0] == 0 {
		return nil
	}
	return slices.Clone(unsafe.Slice((*T)(unsafe.Add(unsafe.Pointer(list), 8)), list[0]))
}

// open returns the session with the Wi-Fi service, and the card.
func (c *wlanCard) open() (windows.Handle, *wlanInterface, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := wlanapi.Load(); err != nil {
		return 0, nil, errMissing // some editions of Windows
	}
	if c.handle == 0 {
		var version uint32
		r, _, _ := procOpenHandle.Call(wlanVersion, 0, uintptr(unsafe.Pointer(&version)), uintptr(unsafe.Pointer(&c.handle)))
		if windows.Errno(uint32(r)) == windows.ERROR_SERVICE_NOT_ACTIVE {
			return 0, nil, errMissing // it stops by itself on a PC without Wi-Fi
		}
		if err := wlanError("WlanOpenHandle", r); err != nil {
			return 0, nil, err
		}
		r, _, _ = procRegisterNotification.Call(uintptr(c.handle), sourceACM, 1, wlanCallback(), uintptr(unsafe.Pointer(c)), 0, 0)
		if err := wlanError("WlanRegisterNotification", r); err != nil {
			c.close()
			return 0, nil, err
		}
	}
	var list *[2]uint32
	r, _, _ := procEnumInterfaces.Call(uintptr(c.handle), 0, uintptr(unsafe.Pointer(&list)))
	if err := wlanError("WlanEnumInterfaces", r); err != nil {
		c.close() // the service may have started again
		return 0, nil, err
	}
	cards := wlanItems[wlanInterface](list)
	if len(cards) == 0 {
		return 0, nil, errMissing
	}
	at := max(0, slices.IndexFunc(cards, func(card wlanInterface) bool { return card.state == interfaceConnected }))
	c.guid = cards[at].guid
	return c.handle, &cards[at], nil
}

func (c *wlanCard) close() {
	_, _, _ = procCloseHandle.Call(uintptr(c.handle), 0)
	c.handle = 0
}

var wlanCallback = sync.OnceValue(func() uintptr {
	return syscall.NewCallback(func(n *wlanNotification, c *wlanCard) uintptr {
		if n.source == sourceACM && (n.code == codeConnected || n.code == codeAttemptFailed) && n.data != nil && uintptr(n.size) >= unsafe.Offsetof(n.data.flags) {
			c.happened(wlanOutcome{windows.UTF16ToString(n.data.profile[:]), n.code == codeConnected, n.data.reason})
		}
		return 0
	})
})

func (c *wlanCard) happened(o wlanOutcome) {
	c.waiting.Lock()
	defer c.waiting.Unlock()
	select {
	case c.outcome <- o: // never when nobody waits: the channel is nil
	default:
	}
}

func (c *wlanCard) Read(context.Context) (WiFi, error) {
	handle, card, err := c.open()
	if err != nil {
		return WiFi{}, err
	}
	wifi := WiFi{Status: c.status(handle, &card.guid), Connected: card.state == interfaceConnected}
	if wifi.Status != StatusOn {
		wifi.Connected = false
		return wifi, nil
	}
	if wifi.Connected {
		wifi.Address = addressOf(card.guid)
	}
	var list *[2]uint32
	r, _, _ := procAvailableNetworkList.Call(uintptr(handle), uintptr(unsafe.Pointer(&card.guid)), 0, 0, uintptr(unsafe.Pointer(&list)))
	err = wlanError("WlanGetAvailableNetworkList", r)
	var networks []wlanNetwork
	if denied(err) {
		wifi.Hidden = true
	} else if err != nil {
		return WiFi{}, err
	} else {
		networks = wlanItems[wlanNetwork](list)
	}
	var profiles *[2]uint32
	r, _, _ = procProfileList.Call(uintptr(handle), uintptr(unsafe.Pointer(&card.guid)), 0, uintptr(unsafe.Pointer(&profiles)))
	if err := wlanError("WlanGetProfileList", r); err != nil {
		return WiFi{}, err
	}
	var names []string
	for _, p := range wlanItems[wlanProfile](profiles) {
		names = append(names, windows.UTF16ToString(p.name[:]))
	}
	var known map[string]wlanEntry
	var current string
	wifi.Networks, known, current = listNetworks(networks, names)
	c.mu.Lock()
	c.known, c.current = known, current
	c.mu.Unlock()
	return wifi, nil
}

// status reads the switch of the card, and the button that some PCs have. A card that does
// not tell is on.
func (c *wlanCard) status(handle windows.Handle, guid *windows.GUID) Status {
	var size uint32
	var radios *wlanRadios
	r, _, _ := procQueryInterface.Call(uintptr(handle), uintptr(unsafe.Pointer(guid)), opcodeRadioState, 0,
		uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&radios)), 0)
	if r != 0 || radios == nil {
		return StatusOn
	}
	defer func() { _, _, _ = procFreeMemory.Call(uintptr(unsafe.Pointer(radios))) }()
	status := StatusOn
	// All of them change together, but the first bytes are enough for a wrong size.
	for i := range min(radios.count, 64, (size-4)/12) {
		if radios.phys[i].hardware == radioOff {
			return StatusBlocked
		}
		if radios.phys[i].software == radioOff {
			status = StatusOff
		}
	}
	return status
}

// listNetworks puts together what is in reach and what Windows knows, with one line for
// each name. current is the profile in use.
func listNetworks(found []wlanNetwork, profiles []string) (list []Network, known map[string]wlanEntry, current string) {
	known = make(map[string]wlanEntry)
	rank := func(n Network) int {
		switch {
		case n.Connected:
			return 2
		case n.Known:
			return 1
		}
		return 0
	}
	inReach := make(map[string]bool)
	for i := range found {
		n := &found[i]
		ssid := slices.Clone(n.ssid.value())
		name := networkName(ssid)
		if n.bssType != bssInfrastructure || name == "" {
			continue // another PC, or a network that hides its name
		}
		entry := wlanEntry{ssid, windows.UTF16ToString(n.profile[:]), n.auth, n.cipher}
		network := Network{
			ID: hex.EncodeToString(ssid), Name: name, Signal: int(min(n.signal, 100)), Security: securityOf(n.auth, n.cipher),
			Known: entry.profile != "", InReach: true, Connected: n.flags&networkConnected != 0,
		}
		if network.Known {
			inReach[entry.profile] = true
		}
		if network.Connected {
			current = entry.profile
		}
		// Windows gives one line with the profile and one without.
		at := slices.IndexFunc(list, func(other Network) bool { return other.ID == network.ID })
		if at < 0 {
			list = append(list, network)
			known[network.ID] = entry
			continue
		}
		signal := max(list[at].Signal, network.Signal)
		if cmp.Compare(rank(network), rank(list[at])) > 0 {
			list[at] = network
			known[network.ID] = entry
		}
		list[at].Signal = signal
	}
	for _, name := range profiles {
		if inReach[name] {
			continue
		}
		network := Network{ID: "profile:" + name, Name: name, Security: SecurityKey, Known: true}
		list = append(list, network)
		known[network.ID] = wlanEntry{profile: name}
	}
	return list, known, current
}

func (c *wlanCard) Scan() error {
	handle, card, err := c.open()
	if err != nil {
		return err
	}
	r, _, _ := procScan.Call(uintptr(handle), uintptr(unsafe.Pointer(&card.guid)), 0, 0, 0)
	return wlanError("WlanScan", r)
}

func (c *wlanCard) Switch(ctx context.Context, on bool) error {
	return switchRadio(ctx, radioWiFi, on)
}

func (c *wlanCard) find(id string) (entry wlanEntry, before string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.known[id]
	if !ok {
		return entry, "", Problem(OutOfReach)
	}
	return entry, c.current, nil
}

func (c *wlanCard) Join(ctx context.Context, id, password string) error {
	entry, before, err := c.find(id)
	if err != nil {
		return err
	}
	handle, card, err := c.open()
	if err != nil {
		return err
	}
	session := &wlanSession{c, handle, card.guid}
	if entry.profile != "" && password == "" {
		return joinKnown(ctx, session, entry.profile, before)
	}
	if entry.ssid == nil {
		return Problem(OutOfReach) // nothing tells its security
	}
	name := cmp.Or(entry.profile, networkName(entry.ssid))
	description, err := profile(name, entry.ssid, entry.auth, entry.cipher, password)
	if err != nil {
		return err
	}
	return joinNew(ctx, session, name, description, before)
}

func (c *wlanCard) Leave() error {
	handle, card, err := c.open()
	if err != nil {
		return err
	}
	r, _, _ := procDisconnect.Call(uintptr(handle), uintptr(unsafe.Pointer(&card.guid)), 0)
	return wlanError("WlanDisconnect", r)
}

func (c *wlanCard) Forget(id string) error {
	entry, _, err := c.find(id)
	if err != nil {
		return err
	}
	handle, card, err := c.open()
	if err != nil {
		return err
	}
	err = (&wlanSession{c, handle, card.guid}).remove(entry.profile)
	if denied(err) {
		return Problem(Refused) // added by the administrator of the PC
	}
	return err
}

// wlanSession does with the real networks what join.go decides.
type wlanSession struct {
	card   *wlanCard
	handle windows.Handle
	guid   windows.GUID
}

func (s *wlanSession) get(name string) (string, uint32, error) {
	wide, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return "", 0, err
	}
	var text *uint16
	var flags uint32
	r, _, _ := procGetProfile.Call(uintptr(s.handle), uintptr(unsafe.Pointer(&s.guid)), uintptr(unsafe.Pointer(wide)), 0,
		uintptr(unsafe.Pointer(&text)), uintptr(unsafe.Pointer(&flags)), 0)
	if windows.Errno(uint32(r)) == windows.ERROR_NOT_FOUND {
		return "", 0, nil
	}
	if err := wlanError("WlanGetProfile", r); err != nil {
		return "", 0, err
	}
	defer func() { _, _, _ = procFreeMemory.Call(uintptr(unsafe.Pointer(text))) }()
	return windows.UTF16PtrToString(text), flags, nil
}

// set never puts the description in its error: it may hold a password.
func (s *wlanSession) set(description string, flags uint32) error {
	wide, err := windows.UTF16PtrFromString(description)
	if err != nil {
		return err
	}
	try := func(flags uint32) error {
		var reason uint32
		r, _, _ := procSetProfile.Call(uintptr(s.handle), uintptr(unsafe.Pointer(&s.guid)), uintptr(flags), uintptr(unsafe.Pointer(wide)), 0, 1, 0, uintptr(unsafe.Pointer(&reason)))
		if err := wlanError("WlanSetProfile", r); err != nil {
			return fmt.Errorf("%w (reason 0x%X)", err, reason)
		}
		return nil
	}
	err = try(flags & profileUser)
	if denied(err) && flags&profileUser == 0 {
		err = try(profileUser) // for this user only, when the PC does not allow more
	}
	if denied(err) {
		return Problem(Refused)
	}
	return err
}

func (s *wlanSession) remove(name string) error {
	wide, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	r, _, _ := procDeleteProfile.Call(uintptr(s.handle), uintptr(unsafe.Pointer(&s.guid)), uintptr(unsafe.Pointer(wide)), 0)
	if windows.Errno(uint32(r)) == windows.ERROR_NOT_FOUND {
		return nil
	}
	return wlanError("WlanDeleteProfile", r)
}

func (s *wlanSession) connect(ctx context.Context, name string) error {
	wide, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	outcomes := make(chan wlanOutcome, 16)
	s.card.waiting.Lock()
	s.card.outcome = outcomes
	s.card.waiting.Unlock()
	defer func() {
		s.card.waiting.Lock()
		s.card.outcome = nil
		s.card.waiting.Unlock()
	}()
	parameters := &wlanParameters{profile: wide, bssType: bssInfrastructure}
	r, _, _ := procConnect.Call(uintptr(s.handle), uintptr(unsafe.Pointer(&s.guid)), uintptr(unsafe.Pointer(parameters)), 0)
	if err := wlanError("WlanConnect", r); err != nil {
		return err
	}
	return await(ctx, outcomes, name)
}

// await reads the outcomes of a connection until the last one. The attempts before it
// often tell more.
func await(ctx context.Context, outcomes <-chan wlanOutcome, name string) error {
	var last uint32
	for {
		select {
		case o := <-outcomes:
			if o.profile != "" && o.profile != name {
				continue // Windows was busy with another one
			}
			if o.final && o.reason == 0 {
				return nil
			}
			if telling(o.reason) || last == 0 {
				last = o.reason
			}
			if o.final {
				return problemOf(last)
			}
		case <-ctx.Done():
			if last != 0 {
				return problemOf(last)
			}
			return Problem(OutOfReach)
		}
	}
}
