package connections

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

// The names are those of the D-Bus API of BlueZ.
const (
	bluez        = "org.bluez"
	bluezAdapter = bluez + ".Adapter1"
	bluezDevice  = bluez + ".Device1"
	bluezAgent   = bluez + ".Agent1"
	bluezManager = bluez + ".AgentManager1"
	agentPath    = dbus.ObjectPath("/org/tivilauncher/agent")

	searchInterval = time.Second

	// Of struct rfkill_event.
	rfkillBluetooth = 2
	rfkillChangeAll = 3
)

// bluetoothRadio is the Bluetooth of this PC.
type bluetoothRadio struct {
	bus    bus
	rfkill string // the switches of /sys, "" for the usual ones
	device string // where they are changed, likewise
}

type bluezObject struct {
	path  dbus.ObjectPath
	props properties
}

// objects returns the adapters and the devices, errMissing without BlueZ.
func objects(ctx context.Context, conn *dbus.Conn) (adapters, devices []bluezObject, err error) {
	var all map[dbus.ObjectPath]map[string]map[string]dbus.Variant
	err = call(ctx, conn, bluez, "/", "org.freedesktop.DBus.ObjectManager.GetManagedObjects").Store(&all)
	if absent(err) {
		return nil, nil, errMissing
	}
	if err != nil {
		return nil, nil, fmt.Errorf("BlueZ: %w", err)
	}
	for _, path := range slices.Sorted(maps.Keys(all)) {
		if p, ok := all[path][bluezAdapter]; ok {
			adapters = append(adapters, bluezObject{path, p})
		}
		if p, ok := all[path][bluezDevice]; ok {
			devices = append(devices, bluezObject{path, p})
		}
	}
	return adapters, devices, nil
}

func (b *bluetoothRadio) open(ctx context.Context) (conn *dbus.Conn, adapters, devices []bluezObject, err error) {
	if conn, err = b.bus.get(); err != nil {
		return nil, nil, nil, err
	}
	adapters, devices, err = objects(ctx, conn)
	if err == nil && len(adapters) == 0 {
		err = errMissing
	}
	return conn, adapters, devices, err
}

func addressOfDevice(d bluezObject) string {
	return strings.ToLower(value[string](d.props, "Address"))
}

// isNamed leaves out what only tells its address: nobody could choose it.
func isNamed(name, address string) bool {
	name = strings.ReplaceAll(strings.ToLower(name), "-", ":")
	return name != "" && !strings.Contains(name, address)
}

func deviceName(d bluezObject) string {
	return strings.TrimSpace(value[string](d.props, "Alias"))
}

func byName(a, b Device) int {
	return strings.Compare(strings.ToLower(a.Name)+a.ID, strings.ToLower(b.Name)+b.ID)
}

// add keeps one line for each address: two adapters may know one device.
func add(devices []Device, device Device) []Device {
	at := slices.IndexFunc(devices, func(d Device) bool { return d.ID == device.ID })
	if at < 0 {
		return append(devices, device)
	}
	devices[at].Connected = devices[at].Connected || device.Connected
	return devices
}

func powered(adapter bluezObject) bool { return value[bool](adapter.props, "Powered") }

// blocked reports whether a button of the PC holds the Bluetooth.
func (b *bluetoothRadio) blocked() bool {
	folder := b.rfkill
	if folder == "" {
		folder = "/sys/class/rfkill"
	}
	switches, _ := filepath.Glob(filepath.Join(folder, "rfkill*"))
	for _, s := range switches {
		kind, _ := os.ReadFile(filepath.Join(s, "type"))
		hard, _ := os.ReadFile(filepath.Join(s, "hard"))
		if strings.TrimSpace(string(kind)) == "bluetooth" && strings.TrimSpace(string(hard)) == "1" {
			return true
		}
	}
	return false
}

// unblock lifts the switch of the software, which BlueZ cannot.
func (b *bluetoothRadio) unblock() error {
	path := b.device
	if path == "" {
		path = "/dev/rfkill"
	}
	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	var event [8]byte
	binary.NativeEndian.PutUint32(event[:], 0) // every one
	event[4], event[5] = rfkillBluetooth, rfkillChangeAll
	_, err = file.Write(event[:])
	return errors.Join(err, file.Close())
}

func (b *bluetoothRadio) Read(ctx context.Context) (Status, []Device, error) {
	_, adapters, found, err := b.open(ctx)
	if err != nil {
		return "", nil, err
	}
	if !slices.ContainsFunc(adapters, powered) {
		if b.blocked() {
			return StatusBlocked, nil, nil
		}
		return StatusOff, nil, nil
	}
	var devices []Device
	for _, d := range found {
		if value[bool](d.props, "Paired") {
			devices = add(devices, Device{ID: addressOfDevice(d), Name: deviceName(d), Connected: value[bool](d.props, "Connected")})
		}
	}
	slices.SortFunc(devices, byName)
	return StatusOn, devices, nil
}

func (b *bluetoothRadio) Switch(ctx context.Context, on bool) error {
	conn, adapters, _, err := b.open(ctx)
	if err != nil {
		return err
	}
	if on {
		if b.blocked() {
			return Problem(Refused)
		}
		_ = b.unblock() // without the right, BlueZ says whether it was needed
	}
	for _, adapter := range adapters {
		// BlueZ takes a moment to follow the switch.
		for try := 0; ; try++ {
			err = setProperty(ctx, conn, bluez, adapter.path, bluezAdapter, "Powered", on)
			if err == nil || denied(err) || try == 5 || ctx.Err() != nil {
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
		if err != nil {
			return refused(err)
		}
	}
	return nil
}

// Search listens for devices ready to be paired. BlueZ stops by itself if the
// launcher goes away.
func (b *bluetoothRadio) Search(ctx context.Context, tell func([]Device)) error {
	conn, adapters, _, err := b.open(ctx)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(adapters, powered)
	if at < 0 {
		return Problem(Failed)
	}
	adapter := adapters[at].path
	if err := call(ctx, conn, bluez, adapter, bluezAdapter+".StartDiscovery").Err; err != nil {
		return refused(err)
	}
	defer func() {
		stop, cancel := context.WithTimeout(context.Background(), cleanTime)
		defer cancel()
		_ = call(stop, conn, bluez, adapter, bluezAdapter+".StopDiscovery").Err
	}()
	ticker := time.NewTicker(searchInterval)
	defer ticker.Stop()
	for {
		_, found, err := objects(ctx, conn)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		var devices []Device
		for _, d := range found {
			// Only what is heard now has a signal.
			_, heard := d.props["RSSI"]
			name, address := strings.TrimSpace(value[string](d.props, "Name")), addressOfDevice(d)
			if heard && !value[bool](d.props, "Paired") && isNamed(name, address) {
				devices = add(devices, Device{ID: address, Name: name})
			}
		}
		slices.SortFunc(devices, byName)
		tell(devices)
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// agent answers what BlueZ asks during one pairing.
type agent struct {
	owner  dbus.Sender // BlueZ: nobody else may ask
	device dbus.ObjectPath
	ask    func(Ask, string) (string, bool)

	mu     sync.Mutex
	asked  bool
	closed bool
	busy   sync.WaitGroup
}

var rejected = dbus.NewError("org.bluez.Error.Rejected", nil)

// enter lets a question in, for the chosen device only.
func (a *agent) enter(sender dbus.Sender, device dbus.ObjectPath) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed || sender != a.owner || device != a.device {
		return false
	}
	a.busy.Add(1)
	return true
}

// question asks the user, once.
func (a *agent) question(what Ask, code string) (typed string, ok bool) {
	a.mu.Lock()
	asked := a.asked
	a.asked = true
	a.mu.Unlock()
	if asked {
		return "", false
	}
	return a.ask(what, code)
}

func (a *agent) RequestPinCode(sender dbus.Sender, device dbus.ObjectPath) (string, *dbus.Error) {
	if !a.enter(sender, device) {
		return "", rejected
	}
	defer a.busy.Done()
	typed, ok := a.question(AskEnter, "")
	if !ok {
		return "", rejected
	}
	return typed, nil
}

func (a *agent) RequestPasskey(sender dbus.Sender, device dbus.ObjectPath) (uint32, *dbus.Error) {
	typed, err := a.RequestPinCode(sender, device)
	if err != nil {
		return 0, err
	}
	key, bad := strconv.ParseUint(typed, 10, 32)
	if bad != nil || key > 999999 {
		return 0, rejected
	}
	return uint32(key), nil
}

func (a *agent) show(sender dbus.Sender, device dbus.ObjectPath, code string) *dbus.Error {
	if !a.enter(sender, device) {
		return rejected
	}
	defer a.busy.Done()
	a.question(AskShow, code)
	return nil
}

func (a *agent) DisplayPinCode(sender dbus.Sender, device dbus.ObjectPath, code string) *dbus.Error {
	return a.show(sender, device, code)
}

// DisplayPasskey comes again at each digit typed on the device.
func (a *agent) DisplayPasskey(sender dbus.Sender, device dbus.ObjectPath, key uint32, _ uint16) *dbus.Error {
	return a.show(sender, device, fmt.Sprintf("%06d", key))
}

func (a *agent) RequestConfirmation(sender dbus.Sender, device dbus.ObjectPath, key uint32) *dbus.Error {
	if !a.enter(sender, device) {
		return rejected
	}
	defer a.busy.Done()
	if _, ok := a.question(AskMatch, fmt.Sprintf("%06d", key)); !ok {
		return rejected
	}
	return nil
}

// Nothing to compare: choosing the device is enough.
func (a *agent) RequestAuthorization(sender dbus.Sender, device dbus.ObjectPath) *dbus.Error {
	if !a.enter(sender, device) {
		return rejected
	}
	a.busy.Done()
	return nil
}

func (a *agent) AuthorizeService(sender dbus.Sender, device dbus.ObjectPath, _ string) *dbus.Error {
	return a.RequestAuthorization(sender, device)
}

func (a *agent) Cancel() *dbus.Error  { return nil }
func (a *agent) Release() *dbus.Error { return nil }

func (b *bluetoothRadio) Pair(ctx context.Context, address string, ask func(Ask, string) (string, bool)) error {
	_, _, found, err := b.open(ctx)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(found, func(d bluezObject) bool { return addressOfDevice(d) == address && !value[bool](d.props, "Paired") })
	if at < 0 {
		return Problem(OutOfReach)
	}
	device := found[at].path
	// A connection of its own: the agent goes away with it.
	conn, err := b.bus.dial()
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	var owner string
	if err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetNameOwner", 0, bluez).Store(&owner); err != nil {
		return err
	}
	a := &agent{owner: dbus.Sender(owner), device: device, ask: ask}
	if err := conn.Export(a, agentPath, bluezAgent); err != nil {
		return err
	}
	defer func() {
		a.mu.Lock()
		a.closed = true
		a.mu.Unlock()
		a.busy.Wait() // ask is not called after this returns
	}()
	if err := call(ctx, conn, bluez, "/org/bluez", bluezManager+".RegisterAgent", agentPath, "KeyboardDisplay").Err; err != nil {
		return refused(err)
	}

	err = call(ctx, conn, bluez, device, bluezDevice+".Pair").Err
	if ctx.Err() != nil {
		stop, cancel := context.WithTimeout(context.Background(), cleanTime)
		defer cancel()
		_ = call(stop, conn, bluez, device, bluezDevice+".CancelPairing").Err
		return ctx.Err()
	}
	if err := pairingProblem(err); err != nil {
		return err
	}
	// Trusted, for it to come back by itself, and used at once.
	if err := setProperty(ctx, conn, bluez, device, bluezDevice, "Trusted", true); err != nil {
		return fmt.Errorf("trust the device: %w", refused(err))
	}
	_ = call(ctx, conn, bluez, device, bluezDevice+".Connect").Err // it is paired even without
	return nil
}

// pairingProblem words what BlueZ answered.
func pairingProblem(err error) error {
	if err == nil {
		return nil
	}
	if denied(err) {
		return Problem(Refused)
	}
	switch strings.TrimPrefix(errorName(err), "org.bluez.Error.") {
	case "AlreadyExists":
		return nil
	case "AuthenticationFailed":
		return Problem(WrongKey)
	case "AuthenticationCanceled":
		return Problem(Cancelled)
	case "AuthenticationRejected":
		return Problem(Refused)
	case "AuthenticationTimeout", "ConnectionAttemptFailed":
		return Problem(OutOfReach)
	case "InProgress":
		return Problem(Busy)
	}
	return err
}

func (b *bluetoothRadio) Forget(ctx context.Context, address string) error {
	conn, _, found, err := b.open(ctx)
	if err != nil {
		return err
	}
	forgotten := false
	var errs []error
	for _, d := range found {
		if addressOfDevice(d) != address || !value[bool](d.props, "Paired") {
			continue
		}
		forgotten = true
		adapter := value[dbus.ObjectPath](d.props, "Adapter")
		errs = append(errs, refused(call(ctx, conn, bluez, adapter, bluezAdapter+".RemoveDevice", d.path).Err))
	}
	if !forgotten {
		return Problem(OutOfReach)
	}
	return errors.Join(errs...)
}
