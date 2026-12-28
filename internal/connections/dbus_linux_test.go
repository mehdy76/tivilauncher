package connections

import (
	"bufio"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// privateBus starts a bus of its own: no test may touch the network of the PC.
func privateBus(t *testing.T) (func() (*dbus.Conn, error), *dbus.Conn) {
	t.Helper()
	cmd := exec.Command("dbus-daemon", "--session", "--nofork", "--print-address")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Skip("no dbus-daemon:", err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	address, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	connect := func() (*dbus.Conn, error) { return dbus.Connect(strings.TrimSpace(address)) }
	server, err := connect()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	return connect, server
}

// object is the properties of one path, by interface.
type object struct {
	mu    sync.Mutex
	faces map[string]properties
}

func (o *object) Get(face, name string) (dbus.Variant, *dbus.Error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.faces[face][name], nil
}
func (o *object) GetAll(face string) (properties, *dbus.Error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	out := properties{}
	for k, v := range o.faces[face] {
		out[k] = v
	}
	return out, nil
}
func (o *object) Set(face, name string, v dbus.Variant) *dbus.Error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.faces[face][name] = v
	return nil
}

func v(value any) dbus.Variant { return dbus.MakeVariant(value) }

func export(t *testing.T, conn *dbus.Conn, what any, path dbus.ObjectPath, face string) {
	t.Helper()
	if err := conn.Export(what, path, face); err != nil {
		t.Fatal(err)
	}
}

func object1(t *testing.T, conn *dbus.Conn, path dbus.ObjectPath, faces map[string]properties) *object {
	o := &object{faces: faces}
	export(t, conn, o, path, "org.freedesktop.DBus.Properties")
	return o
}

func failure(name string) *dbus.Error { return dbus.NewError(name, []any{"simulated"}) }

const (
	device = nmPath + "/Devices/2"
	home   = nmSettings + "/1"
	added  = nmSettings + "/2"
)

// fakeNM connects when the password is the right one.
type fakeNM struct {
	t    *testing.T
	conn *dbus.Conn

	mu      sync.Mutex
	saved   map[dbus.ObjectPath]settings
	done    []string
	deny    bool // only connections of the user
	given   settings
	card    *object
	manager *object
}

func (f *fakeNM) note(what string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.done = append(f.done, what)
}

// The bus answers on goroutines of its own: the test reads and writes under the lock.
func (f *fakeNM) did() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.done)
}
func (f *fakeNM) forget() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.done = nil
}
func (f *fakeNM) refuse(deny bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deny = deny
}
func (f *fakeNM) refuses() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.deny
}
func (f *fakeNM) kept(path dbus.ObjectPath) settings {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.saved[path]
}
func (f *fakeNM) received() settings {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.given
}

func (f *fakeNM) GetDevices() ([]dbus.ObjectPath, *dbus.Error) {
	return []dbus.ObjectPath{nmPath + "/Devices/1", device}, nil
}

func (f *fakeNM) result(active dbus.ObjectPath, ok bool) {
	state, reason := uint32(deviceFailed), uint32(stateNoSecrets)
	if ok {
		state, reason = deviceActivated, 0
		_ = f.card.Set(nmDevice, "ActiveConnection", v(active))
	}
	_ = f.conn.Emit(device, nmDevice+".StateChanged", state, uint32(50), reason)
}

func (f *fakeNM) ActivateConnection(connection, _, _ dbus.ObjectPath) (dbus.ObjectPath, *dbus.Error) {
	f.note("activate " + string(connection))
	go f.result(nmPath+"/Active/1", true)
	return nmPath + "/Active/1", nil
}

func (f *fakeNM) AddAndActivateConnection2(s settings, _, _ dbus.ObjectPath, options map[string]dbus.Variant) (dbus.ObjectPath, dbus.ObjectPath, map[string]dbus.Variant, *dbus.Error) {
	if f.refuses() && s["connection"]["permissions"].Value() == nil {
		return "/", "/", nil, failure(nm + ".Settings.PermissionDenied")
	}
	if options["persist"].Value() != "memory" {
		f.t.Error("kept before it works")
	}
	f.mu.Lock()
	f.saved[added], f.given = s, s
	f.mu.Unlock()
	f.note("add")
	go f.result(nmPath+"/Active/2", s[securityType]["psk"].Value() == "right password")
	return added, nmPath + "/Active/2", nil, nil
}

type fakeList struct{ f *fakeNM }

func (l fakeList) ListConnections() ([]dbus.ObjectPath, *dbus.Error) {
	l.f.mu.Lock()
	defer l.f.mu.Unlock()
	var paths []dbus.ObjectPath
	for p := range l.f.saved {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	return paths, nil
}

type fakeConnection struct {
	f    *fakeNM
	path dbus.ObjectPath
}

func (c fakeConnection) GetSettings() (settings, *dbus.Error) {
	c.f.mu.Lock()
	defer c.f.mu.Unlock()
	return c.f.saved[c.path], nil
}
func (c fakeConnection) Save() *dbus.Error { c.f.note("save " + string(c.path)); return nil }
func (c fakeConnection) Delete() *dbus.Error {
	c.f.note("delete " + string(c.path))
	c.f.mu.Lock()
	defer c.f.mu.Unlock()
	delete(c.f.saved, c.path)
	return nil
}

type fakeWireless struct{ f *fakeNM }

func (w fakeWireless) GetAllAccessPoints() ([]dbus.ObjectPath, *dbus.Error) {
	return []dbus.ObjectPath{nmPath + "/AccessPoint/1", nmPath + "/AccessPoint/2", nmPath + "/AccessPoint/3"}, nil
}
func (w fakeWireless) RequestScan(map[string]dbus.Variant) *dbus.Error {
	return failure(nmDevice + ".NotAllowed")
}

type fakeDevice struct{ f *fakeNM }

func (d fakeDevice) Disconnect() *dbus.Error { d.f.note("disconnect"); return nil }

func newFakeNM(t *testing.T) (*fakeNM, *wlanCard) {
	connect, conn := privateBus(t)
	f := &fakeNM{t: t, conn: conn, saved: map[dbus.ObjectPath]settings{
		home:              {wirelessType: {"ssid": v([]byte("Home"))}},
		nmSettings + "/3": {wirelessType: {"ssid": v([]byte("Holidays"))}},
		nmSettings + "/4": {"802-3-ethernet": {}},
	}}
	export(t, conn, f, nmPath, nm)
	f.manager = object1(t, conn, nmPath, map[string]properties{nm: {"WirelessEnabled": v(true), "WirelessHardwareEnabled": v(true)}})
	export(t, conn, fakeList{f}, nmSettings, nm+".Settings")
	for _, path := range []dbus.ObjectPath{home, added, nmSettings + "/3", nmSettings + "/4"} {
		export(t, conn, fakeConnection{f, path}, path, nmConnection)
	}
	object1(t, conn, nmPath+"/Devices/1", map[string]properties{nmDevice: {"DeviceType": v(uint32(1))}})
	f.card = object1(t, conn, device, map[string]properties{
		nmDevice: {"DeviceType": v(uint32(deviceWifi)), "State": v(uint32(deviceActivated)),
			"ActiveConnection": v(nmPath + "/Active/1"), "Ip4Config": v(nmPath + "/IP4Config/1")},
		nmWireless: {"ActiveAccessPoint": v(nmPath + "/AccessPoint/1")},
	})
	export(t, conn, fakeWireless{f}, device, nmWireless)
	export(t, conn, fakeDevice{f}, device, nmDevice)
	object1(t, conn, nmPath+"/Active/1", map[string]properties{nmActive: {"Connection": v(home)}})
	object1(t, conn, nmPath+"/IP4Config/1", map[string]properties{nm + ".IP4Config": {
		"AddressData": v([]map[string]dbus.Variant{{"address": v("192.168.1.5"), "prefix": v(uint32(24))}})}})
	for path, ap := range map[string]struct {
		ssid   string
		signal byte
		rsn    uint32
	}{"1": {"Home", 70, keyPSK | keySAE}, "2": {"Cafe", 40, 0}, "3": {"Office", 30, key8021X}} {
		object1(t, conn, nmPath+"/AccessPoint/"+dbus.ObjectPath(path), map[string]properties{nmAP: {
			"Ssid": v([]byte(ap.ssid)), "Strength": v(ap.signal), "Mode": v(uint32(modeInfrastructure)),
			"Flags": v(uint32(0)), "WpaFlags": v(uint32(0)), "RsnFlags": v(ap.rsn)}})
	}
	if _, err := conn.RequestName(nm, 0); err != nil {
		t.Fatal(err)
	}
	return f, &wlanCard{bus: bus{connect: connect}}
}

func TestNetworkManager(t *testing.T) {
	f, card := newFakeNM(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	wifi, err := card.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []Network{
		{ID: "486f6d65", Name: "Home", Signal: 70, Security: SecurityKey, Known: true, InReach: true, Connected: true},
		{ID: "43616665", Name: "Cafe", Signal: 40, Security: SecurityOpen, InReach: true},
		{ID: "4f6666696365", Name: "Office", Signal: 30, Security: SecurityOther, InReach: true},
		{ID: "profile:486f6c6964617973", Name: "Holidays", Security: SecurityKey, Known: true},
	}
	if wifi.Status != StatusOn || !wifi.Connected || wifi.Address != "192.168.1.5" || !slices.Equal(wifi.Networks, want) {
		t.Errorf("%+v", wifi)
	}
	if err := card.Scan(); err != nil {
		t.Error(err)
	}

	// A wrong password: nothing is kept, and the network in use comes back.
	if err := card.Join(ctx, "486f6d65", "wrong password"); !errors.Is(err, Problem(WrongKey)) {
		t.Errorf("wrong: %v", err)
	} else if strings.Contains(err.Error(), "wrong password") {
		t.Error("the password is told")
	}
	if got := []string{"add", "delete " + string(added), "activate " + string(home)}; !slices.Equal(f.did(), got) {
		t.Errorf("done %q", f.did())
	}
	if f.kept(home) == nil {
		t.Error("the one that worked is gone")
	}

	f.forget()
	f.refuse(true)
	if err := card.Join(ctx, "486f6d65", "right password"); err != nil {
		t.Errorf("right: %v", err)
	}
	if got := []string{"add", "save " + string(added), "delete " + string(home)}; !slices.Equal(f.did(), got) {
		t.Errorf("done %q", f.did())
	}
	if given := f.received(); given["connection"]["permissions"].Value() == nil || given[securityType]["key-mgmt"].Value() != "wpa-psk" {
		t.Error("wrong settings")
	}

	f.forget()
	for id, want := range map[string]string{"4f6666696365": Unsupported, "nobody": OutOfReach} {
		if err := card.Join(ctx, id, "right password"); !errors.Is(err, Problem(want)) {
			t.Errorf("%s: %v", id, err)
		}
	}
	if err := card.Join(ctx, "profile:486f6c6964617973", ""); err != nil {
		t.Error("known:", err)
	}
	if err := card.Leave(); err != nil {
		t.Error(err)
	}
	if err := card.Forget("profile:486f6c6964617973"); err != nil {
		t.Error(err)
	}
	if got := []string{"activate " + string(nmSettings+"/3"), "disconnect", "delete " + string(nmSettings+"/3")}; !slices.Equal(f.did(), got) {
		t.Errorf("done %q", f.did())
	}
	if err := card.Switch(ctx, false); err != nil {
		t.Error(err)
	}
	if wifi, err := card.Read(ctx); err != nil || wifi.Status != StatusOff || wifi.Connected {
		t.Errorf("off: %+v, %v", wifi, err)
	}
	_ = f.manager.Set(nm, "WirelessHardwareEnabled", v(false))
	if wifi, err := card.Read(ctx); err != nil || wifi.Status != StatusBlocked {
		t.Errorf("blocked: %+v, %v", wifi, err)
	}
}

func TestNoServices(t *testing.T) {
	connect, _ := privateBus(t)
	if _, err := (&wlanCard{bus: bus{connect: connect}}).Read(t.Context()); !errors.Is(err, errMissing) {
		t.Error("Wi-Fi:", err)
	}
	if _, _, err := (&bluetoothRadio{bus: bus{connect: connect}}).Read(t.Context()); !errors.Is(err, errMissing) {
		t.Error("Bluetooth:", err)
	}
	none := func() (*dbus.Conn, error) { return nil, errors.New("no bus") }
	if _, err := (&wlanCard{bus: bus{connect: none}}).Read(t.Context()); !errors.Is(err, errMissing) {
		t.Error("no bus:", err)
	}
}

// fakeBlueZ has a headset to pair, that shows a code to compare.
type fakeBlueZ struct {
	t    *testing.T
	conn *dbus.Conn

	mu      sync.Mutex
	objects map[dbus.ObjectPath]map[string]properties
	agent   dbus.Sender
	done    []string
}

const (
	adapterPath = dbus.ObjectPath("/org/bluez/hci0")
	headset     = adapterPath + "/dev_AA"
	remote      = adapterPath + "/dev_BB"
)

func (f *fakeBlueZ) note(what string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.done = append(f.done, what)
}
func (f *fakeBlueZ) did() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.done)
}
func (f *fakeBlueZ) set(path dbus.ObjectPath, face, name string, value any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.objects[path][face][name] = v(value)
}

func (f *fakeBlueZ) GetManagedObjects() (map[dbus.ObjectPath]map[string]properties, *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[dbus.ObjectPath]map[string]properties{}
	for path, faces := range f.objects {
		out[path] = map[string]properties{}
		for face, p := range faces {
			copied := properties{}
			for k, value := range p {
				copied[k] = value
			}
			out[path][face] = copied
		}
	}
	return out, nil
}

type fakeAdapter struct{ f *fakeBlueZ }

func (a fakeAdapter) StartDiscovery() *dbus.Error { a.f.note("search"); return nil }
func (a fakeAdapter) StopDiscovery() *dbus.Error  { a.f.note("stop"); return nil }
func (a fakeAdapter) RemoveDevice(path dbus.ObjectPath) *dbus.Error {
	a.f.note("remove " + string(path))
	return nil
}

type fakeSettings struct{ f *fakeBlueZ }

func (s fakeSettings) Set(face, name string, value dbus.Variant) *dbus.Error {
	s.f.set(adapterPath, face, name, value.Value())
	return nil
}

type fakeAgents struct{ f *fakeBlueZ }

func (a fakeAgents) RegisterAgent(sender dbus.Sender, _ dbus.ObjectPath, capability string) *dbus.Error {
	a.f.mu.Lock()
	defer a.f.mu.Unlock()
	a.f.agent = sender
	return nil
}

type fakePairing struct{ f *fakeBlueZ }

func (p fakePairing) Pair() *dbus.Error {
	p.f.mu.Lock()
	agent := p.f.conn.Object(string(p.f.agent), agentPath)
	p.f.mu.Unlock()
	if err := agent.Call(bluezAgent+".RequestConfirmation", 0, remote, uint32(1)).Err; err == nil {
		p.f.t.Error("the agent answers for another device")
	}
	if err := agent.Call(bluezAgent+".RequestConfirmation", 0, headset, uint32(42)).Err; err != nil {
		return failure("org.bluez.Error.AuthenticationRejected")
	}
	p.f.note("paired")
	return nil
}
func (p fakePairing) Connect() *dbus.Error       { p.f.note("connect"); return nil }
func (p fakePairing) CancelPairing() *dbus.Error { return nil }

type fakeTrust struct{ f *fakeBlueZ }

func (s fakeTrust) Set(_, name string, _ dbus.Variant) *dbus.Error { s.f.note(name); return nil }

func TestBlueZ(t *testing.T) {
	connect, conn := privateBus(t)
	f := &fakeBlueZ{t: t, conn: conn, objects: map[dbus.ObjectPath]map[string]properties{
		adapterPath: {bluezAdapter: {"Powered": v(true)}},
		headset:     {bluezDevice: {"Address": v("AA:00:00:00:00:01"), "Name": v("Headset"), "Alias": v("Headset"), "RSSI": v(int16(-50))}},
		remote: {bluezDevice: {"Address": v("BB:00:00:00:00:02"), "Alias": v("Remote"), "Name": v("Remote"),
			"Paired": v(true), "Connected": v(true), "Adapter": v(adapterPath)}},
		adapterPath + "/dev_CC": {bluezDevice: {"Address": v("CC:00:00:00:00:03"), "Alias": v("CC-00-00-00-00-03"), "RSSI": v(int16(-50))}},
	}}
	export(t, conn, f, "/", "org.freedesktop.DBus.ObjectManager")
	export(t, conn, fakeAdapter{f}, adapterPath, bluezAdapter)
	export(t, conn, fakeSettings{f}, adapterPath, "org.freedesktop.DBus.Properties")
	export(t, conn, fakeAgents{f}, "/org/bluez", bluezManager)
	export(t, conn, fakePairing{f}, headset, bluezDevice)
	export(t, conn, fakeTrust{f}, headset, "org.freedesktop.DBus.Properties")
	if _, err := conn.RequestName(bluez, 0); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	event := filepath.Join(dir, "rfkill")
	if err := os.WriteFile(event, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	b := &bluetoothRadio{bus: bus{connect: connect}, rfkill: dir, device: event}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()

	status, devices, err := b.Read(ctx)
	if status != StatusOn || err != nil || !slices.Equal(devices, []Device{{ID: "bb:00:00:00:00:02", Name: "Remote", Connected: true}}) {
		t.Errorf("%q %+v %v", status, devices, err)
	}
	search, stop := context.WithCancel(ctx)
	var found []Device
	if err := b.Search(search, func(d []Device) { found = d; stop() }); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(found, []Device{{ID: "aa:00:00:00:00:01", Name: "Headset"}}) {
		t.Errorf("found %+v", found)
	}
	var asked []string
	answer := func(ok bool) func(Ask, string) (string, bool) {
		return func(what Ask, code string) (string, bool) {
			asked = append(asked, string(what)+" "+code)
			return "", ok
		}
	}
	if err := b.Pair(ctx, "aa:00:00:00:00:01", answer(false)); !errors.Is(err, Problem(Refused)) {
		t.Error("refused:", err)
	}
	if err := b.Pair(ctx, "aa:00:00:00:00:01", answer(true)); err != nil {
		t.Error(err)
	}
	if !slices.Equal(asked, []string{"match 000042", "match 000042"}) {
		t.Errorf("asked %q", asked)
	}
	if err := b.Forget(ctx, "bb:00:00:00:00:02"); err != nil {
		t.Error(err)
	}
	if err := b.Forget(ctx, "aa:00:00:00:00:01"); !errors.Is(err, Problem(OutOfReach)) {
		t.Error("not paired:", err)
	}
	if want := []string{"search", "stop", "paired", "Trusted", "connect", "remove " + string(remote)}; !slices.Equal(f.did(), want) {
		t.Errorf("done %q", f.did())
	}

	if err := b.Switch(ctx, false); err != nil {
		t.Error(err)
	}
	if status, _, _ := b.Read(ctx); status != StatusOff {
		t.Error("off:", status)
	}
	if err := os.MkdirAll(filepath.Join(dir, "rfkill0"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"type": "bluetooth\n", "hard": "1\n"} {
		if err := os.WriteFile(filepath.Join(dir, "rfkill0", name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if status, _, _ := b.Read(ctx); status != StatusBlocked {
		t.Error("blocked:", status)
	}
	if err := b.Switch(ctx, true); !errors.Is(err, Problem(Refused)) {
		t.Error("blocked switch:", err)
	}
}

func TestCards(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"eth0/type": "1", "eth0/device/x": "", "eth0/carrier": "1", "eth0/speed": "1000",
		"eth1/type": "1", "eth1/device/x": "",
		"wlan0/type": "1", "wlan0/device/x": "", "wlan0/wireless/x": "",
		"docker0/type": "1", "docker0/carrier": "1", "lo/type": "772",
	} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cards, err := cardsIn(dir, func(string) string { return "10.0.0.2" })
	want := []Card{{Name: "eth0", Plugged: true, Speed: 1_000_000_000, Address: "10.0.0.2"}, {Name: "eth1"}}
	if err != nil || !slices.Equal(cards, want) {
		t.Errorf("%+v, %v", cards, err)
	}
}
