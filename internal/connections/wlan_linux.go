package connections

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os/user"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

// The names and values are those of the D-Bus API of NetworkManager.
const (
	nm           = "org.freedesktop.NetworkManager"
	nmPath       = dbus.ObjectPath("/org/freedesktop/NetworkManager")
	nmSettings   = nmPath + "/Settings"
	nmDevice     = nm + ".Device"
	nmWireless   = nm + ".Device.Wireless"
	nmAP         = nm + ".AccessPoint"
	nmConnection = nm + ".Settings.Connection"
	nmActive     = nm + ".Connection.Active"

	wirelessType = "802-11-wireless"
	securityType = "802-11-wireless-security"

	deviceWifi      = 2
	deviceActivated = 100
	deviceFailed    = 120

	modeInfrastructure = 2

	// Flags of an access point, and of what its WPA and RSN offer.
	apPrivacy = 0x1
	keyPSK    = 0x100
	key8021X  = 0x200
	keySAE    = 0x400
	keyOWE    = 0x800
	keyOWETM  = 0x1000
	keySuiteB = 0x2000

	// NMDeviceStateReason.
	stateNoSecrets            = 7
	stateSupplicantDisconnect = 8
	stateSupplicantConfig     = 9
	stateSupplicantFailed     = 10
	stateSupplicantTimeout    = 11
	stateSSIDNotFound         = 53

	// cleanTime is what is given to undo a connection, after the one of joining.
	cleanTime = 5 * time.Second
)

type settings map[string]map[string]dbus.Variant

// wlanCard is the Wi-Fi card of the PC, or the one in use when there are several.
type wlanCard struct {
	bus bus

	mu      sync.Mutex
	known   map[string]wlanEntry // by the ID of the networks, when last read
	current dbus.ObjectPath      // connection in use, "" when unknown
}

type wlanEntry struct {
	ssid     []byte
	saved    []dbus.ObjectPath // connections that NetworkManager has for it
	point    dbus.ObjectPath   // the strongest access point, "" out of reach
	security Security
	keys     string // key-mgmt for a new connection
}

type wlanDevice struct {
	path  dbus.ObjectPath
	props properties
}

// open returns the card, errMissing without one or without NetworkManager.
func (c *wlanCard) open(ctx context.Context) (*dbus.Conn, wlanDevice, error) {
	var found wlanDevice
	conn, err := c.bus.get()
	if err != nil {
		return nil, found, err
	}
	var devices []dbus.ObjectPath
	err = call(ctx, conn, nm, nmPath, nm+".GetDevices").Store(&devices)
	if absent(err) {
		return nil, found, errMissing
	}
	if err != nil {
		return nil, found, fmt.Errorf("NetworkManager: %w", err)
	}
	for _, path := range devices {
		props, err := allProperties(ctx, conn, nm, path, nmDevice)
		if err != nil || value[uint32](props, "DeviceType") != deviceWifi {
			continue // gone meanwhile, or another kind
		}
		if found.path == "" || value[uint32](props, "State") == deviceActivated {
			found = wlanDevice{path, props}
		}
	}
	if found.path == "" {
		return nil, found, errMissing
	}
	return conn, found, nil
}

func (c *wlanCard) Read(ctx context.Context) (WiFi, error) {
	conn, card, err := c.open(ctx)
	if err != nil {
		return WiFi{}, err
	}
	manager, err := allProperties(ctx, conn, nm, nmPath, nm)
	if err != nil {
		return WiFi{}, err
	}
	switch {
	case !value[bool](manager, "WirelessHardwareEnabled"):
		return WiFi{Status: StatusBlocked}, nil
	case !value[bool](manager, "WirelessEnabled"):
		return WiFi{Status: StatusOff}, nil
	}
	wifi := WiFi{Status: StatusOn, Connected: value[uint32](card.props, "State") == deviceActivated}

	var current dbus.ObjectPath
	if wifi.Connected {
		wifi.Address = addressOf(ctx, conn, value[dbus.ObjectPath](card.props, "Ip4Config"))
	}
	if active := value[dbus.ObjectPath](card.props, "ActiveConnection"); active != "" && active != "/" {
		if props, err := allProperties(ctx, conn, nm, active, nmActive); err == nil {
			current = value[dbus.ObjectPath](props, "Connection")
		}
	}
	radio, err := allProperties(ctx, conn, nm, card.path, nmWireless)
	if err != nil {
		return WiFi{}, err
	}
	var paths []dbus.ObjectPath
	if err := call(ctx, conn, nm, card.path, nmWireless+".GetAllAccessPoints").Store(&paths); err != nil {
		return WiFi{}, err
	}
	var points []accessPoint
	for _, path := range paths {
		props, err := allProperties(ctx, conn, nm, path, nmAP)
		if err != nil {
			continue // out of reach meanwhile
		}
		points = append(points, accessPoint{
			path: path, ssid: value[[]byte](props, "Ssid"), signal: int(value[byte](props, "Strength")),
			mode: value[uint32](props, "Mode"), flags: value[uint32](props, "Flags"),
			security:  value[uint32](props, "WpaFlags") | value[uint32](props, "RsnFlags"),
			connected: wifi.Connected && path == value[dbus.ObjectPath](radio, "ActiveAccessPoint"),
		})
	}
	saved, err := savedNetworks(ctx, conn)
	if err != nil {
		return WiFi{}, err
	}
	var known map[string]wlanEntry
	wifi.Networks, known = listNetworks(points, saved)
	c.mu.Lock()
	c.known, c.current = known, current
	c.mu.Unlock()
	return wifi, nil
}

func addressOf(ctx context.Context, conn *dbus.Conn, config dbus.ObjectPath) string {
	if config == "" || config == "/" {
		return ""
	}
	props, err := allProperties(ctx, conn, nm, config, nm+".IP4Config")
	if err != nil {
		return ""
	}
	for _, a := range value[[]map[string]dbus.Variant](props, "AddressData") {
		if ip := value[string](a, "address"); ip != "" {
			return ip
		}
	}
	return ""
}

type savedNetwork struct {
	path dbus.ObjectPath
	ssid []byte
}

// savedNetworks asks NetworkManager for those that it knows, without their passwords.
func savedNetworks(ctx context.Context, conn *dbus.Conn) ([]savedNetwork, error) {
	var paths []dbus.ObjectPath
	if err := call(ctx, conn, nm, nmSettings, nm+".Settings.ListConnections").Store(&paths); err != nil {
		return nil, err
	}
	var found []savedNetwork
	for _, path := range paths {
		var s settings
		if call(ctx, conn, nm, path, nmConnection+".GetSettings").Store(&s) != nil {
			continue // of another user
		}
		w := properties(s[wirelessType])
		// A hotspot of this PC is not a network to join.
		if ssid := value[[]byte](w, "ssid"); len(ssid) > 0 && (value[string](w, "mode") == "" || value[string](w, "mode") == "infrastructure") {
			found = append(found, savedNetwork{path, ssid})
		}
	}
	return found, nil
}

type accessPoint struct {
	path        dbus.ObjectPath
	ssid        []byte
	signal      int
	mode, flags uint32
	security    uint32
	connected   bool
}

// securityFor tells what the launcher can do with an access point, and how.
func securityFor(flags, offers uint32) (Security, string) {
	switch {
	case offers&keyPSK != 0:
		return SecurityKey, "wpa-psk" // for the boxes that also offer WPA3
	case offers&keySAE != 0:
		return SecurityKey, "sae"
	case offers&(keyOWE|keyOWETM) != 0:
		return SecurityOpen, "owe" // encrypted, without a password
	case offers&(key8021X|keySuiteB) != 0 || offers != 0 || flags&apPrivacy != 0:
		return SecurityOther, "" // an account, or WEP
	}
	return SecurityOpen, ""
}

// listNetworks puts together what is in reach and what NetworkManager knows, with
// one line for each name.
func listNetworks(points []accessPoint, saved []savedNetwork) (list []Network, known map[string]wlanEntry) {
	known = make(map[string]wlanEntry)
	connections := map[string][]dbus.ObjectPath{}
	for _, s := range saved {
		id := hex.EncodeToString(s.ssid)
		connections[id] = append(connections[id], s.path)
	}
	// The one in use first, then the strongest: its security is the one kept.
	slices.SortStableFunc(points, func(a, b accessPoint) int {
		if a.connected != b.connected {
			if a.connected {
				return -1
			}
			return 1
		}
		return b.signal - a.signal
	})
	for _, p := range points {
		name := networkName(p.ssid)
		id := hex.EncodeToString(p.ssid)
		// Another PC, or a network that hides its name.
		if _, seen := known[id]; seen || p.mode != modeInfrastructure || name == "" {
			continue
		}
		security, keys := securityFor(p.flags, p.security)
		list = append(list, Network{
			ID: id, Name: name, Signal: min(p.signal, 100), Security: security,
			Known: len(connections[id]) > 0, InReach: true, Connected: p.connected,
		})
		known[id] = wlanEntry{ssid: p.ssid, saved: connections[id], point: p.path, security: security, keys: keys}
	}
	for _, s := range saved {
		id := hex.EncodeToString(s.ssid)
		if _, inReach := known[id]; inReach {
			continue
		}
		if _, listed := known["profile:"+id]; listed {
			continue
		}
		list = append(list, Network{ID: "profile:" + id, Name: networkName(s.ssid), Security: SecurityKey, Known: true})
		known["profile:"+id] = wlanEntry{ssid: s.ssid, saved: connections[id]}
	}
	return list, known
}

func (c *wlanCard) Scan() error {
	ctx, cancel := context.WithTimeout(context.Background(), lookTimeout)
	defer cancel()
	conn, card, err := c.open(ctx)
	if err != nil {
		return err
	}
	err = call(ctx, conn, nm, card.path, nmWireless+".RequestScan", map[string]dbus.Variant{}).Err
	// Refused while it scans or connects already.
	if strings.HasSuffix(errorName(err), ".NotAllowed") {
		return nil
	}
	return err
}

func (c *wlanCard) Switch(ctx context.Context, on bool) error {
	conn, _, err := c.open(ctx)
	if err != nil {
		return err
	}
	return refused(setProperty(ctx, conn, nm, nmPath, nm, "WirelessEnabled", on))
}

func (c *wlanCard) find(id string) (entry wlanEntry, before dbus.ObjectPath, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.known[id]
	if !ok {
		return entry, "", Problem(OutOfReach)
	}
	return entry, c.current, nil
}

// Join sends the password to NetworkManager over D-Bus only, and keeps it out of
// every error.
func (c *wlanCard) Join(ctx context.Context, id, password string) error {
	entry, before, err := c.find(id)
	if err != nil {
		return err
	}
	conn, card, err := c.open(ctx)
	if err != nil {
		return err
	}
	session := &wlanSession{conn, card.path, entry.point}
	if len(entry.saved) > 0 && password == "" {
		name := entry.saved[0]
		if slices.Contains(entry.saved, before) {
			name = before
		}
		return joinKnown(ctx, session, string(name), string(before))
	}
	if entry.point == "" {
		return Problem(OutOfReach) // nothing tells its security
	}
	description, err := describe(entry, password)
	if err != nil {
		return err
	}
	added, err := session.join(ctx, description)
	if err != nil {
		if added != "" {
			clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanTime)
			defer cancel()
			// A wrong password would be tried again for ever.
			err = errors.Join(err, call(clean, conn, nm, added, nmConnection+".Delete").Err)
		}
		// The connection that was in use may be one of those of this network,
		// which are still there.
		return comeBack(ctx, session.anywhere(), err, string(added), string(before))
	}
	if err := call(ctx, conn, nm, added, nmConnection+".Save").Err; err != nil {
		return fmt.Errorf("keep the network: %w", refused(err))
	}
	for _, old := range entry.saved {
		_ = call(ctx, conn, nm, old, nmConnection+".Delete").Err // a second one with a wrong password
	}
	return nil
}

// describe makes the connection of a new network.
func describe(entry wlanEntry, password string) (settings, error) {
	if entry.security == SecurityOther {
		return nil, Problem(Unsupported)
	}
	s := settings{
		"connection": {"id": dbus.MakeVariant(networkName(entry.ssid)), "type": dbus.MakeVariant(wirelessType)},
		wirelessType: {"ssid": dbus.MakeVariant(entry.ssid)},
	}
	if entry.keys != "" {
		s[securityType] = map[string]dbus.Variant{"key-mgmt": dbus.MakeVariant(entry.keys)}
	}
	if entry.security == SecurityKey {
		if _, ok := checkKey(password); !ok {
			return nil, Problem(WrongKey)
		}
		s[securityType]["psk"] = dbus.MakeVariant(password)
	}
	return s, nil
}

func (c *wlanCard) Leave() error {
	ctx, cancel := context.WithTimeout(context.Background(), switchTimeout)
	defer cancel()
	conn, card, err := c.open(ctx)
	if err != nil {
		return err
	}
	return refused(call(ctx, conn, nm, card.path, nmDevice+".Disconnect").Err)
}

func (c *wlanCard) Forget(id string) error {
	entry, _, err := c.find(id)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), switchTimeout)
	defer cancel()
	conn, _, err := c.open(ctx)
	if err != nil {
		return err
	}
	for _, path := range entry.saved {
		err := call(ctx, conn, nm, path, nmConnection+".Delete").Err
		if err != nil && !strings.HasSuffix(errorName(err), ".UnknownObject") {
			return refused(err)
		}
	}
	return nil
}

// wlanSession activates connections on one card. point is the access point of the
// network that is being joined.
type wlanSession struct {
	conn          *dbus.Conn
	device, point dbus.ObjectPath
}

// anywhere lets NetworkManager choose the access point, for another network.
func (s *wlanSession) anywhere() *wlanSession { return &wlanSession{s.conn, s.device, ""} }

func (s *wlanSession) connect(ctx context.Context, name string) error {
	point := s.point
	if point == "" {
		point = "/"
	}
	return s.activate(ctx, func() (active dbus.ObjectPath, err error) {
		err = call(ctx, s.conn, nm, nmPath, nm+".ActivateConnection", dbus.ObjectPath(name), s.device, point).Store(&active)
		return active, refused(err)
	})
}

// join adds a connection in memory only and activates it. added is it, once
// NetworkManager has it.
func (s *wlanSession) join(ctx context.Context, description settings) (added dbus.ObjectPath, err error) {
	add := func() (active dbus.ObjectPath, err error) {
		var result map[string]dbus.Variant
		err = call(ctx, s.conn, nm, nmPath, nm+".AddAndActivateConnection2", description, s.device, s.point,
			map[string]dbus.Variant{"persist": dbus.MakeVariant("memory")}).Store(&added, &active, &result)
		return active, err
	}
	err = s.activate(ctx, func() (dbus.ObjectPath, error) {
		active, err := add()
		if denied(err) {
			// For this user only, when the PC does not allow more.
			me, unknown := user.Current()
			if unknown != nil {
				return "", Problem(Refused)
			}
			description["connection"]["permissions"] = dbus.MakeVariant([]string{"user:" + me.Username + ":"})
			active, err = add()
		}
		return active, refused(err)
	})
	return added, err
}

// activate starts a connection and waits for the card to say how it went.
func (s *wlanSession) activate(ctx context.Context, start func() (dbus.ObjectPath, error)) error {
	signals := make(chan *dbus.Signal, 32)
	s.conn.Signal(signals)
	defer s.conn.RemoveSignal(signals)
	match := []dbus.MatchOption{dbus.WithMatchObjectPath(s.device), dbus.WithMatchInterface(nmDevice), dbus.WithMatchMember("StateChanged")}
	if err := s.conn.AddMatchSignalContext(ctx, match...); err != nil {
		return err
	}
	defer func() { _ = s.conn.RemoveMatchSignal(match...) }()
	active, err := start()
	if err != nil {
		return err
	}
	for {
		select {
		case signal, ok := <-signals:
			if !ok {
				return Problem(Failed)
			}
			if signal.Path != s.device || signal.Name != nmDevice+".StateChanged" || len(signal.Body) != 3 {
				continue
			}
			state, _ := signal.Body[0].(uint32)
			reason, _ := signal.Body[2].(uint32)
			switch state {
			case deviceFailed:
				return stateProblem(reason)
			case deviceActivated:
				props, err := allProperties(ctx, s.conn, nm, s.device, nmDevice)
				if err == nil && value[dbus.ObjectPath](props, "ActiveConnection") == active {
					return nil
				}
			}
		case <-ctx.Done():
			return Problem(OutOfReach)
		}
	}
}

// stateProblem words the reason why the card did not connect.
func stateProblem(reason uint32) Problem {
	switch reason {
	case stateNoSecrets, stateSupplicantDisconnect, stateSupplicantConfig, stateSupplicantFailed, stateSupplicantTimeout:
		return WrongKey
	case stateSSIDNotFound:
		return OutOfReach
	}
	return Failed
}
