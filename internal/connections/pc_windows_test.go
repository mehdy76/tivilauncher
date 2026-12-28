package connections

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// TestThisPC only reads. It tells no name, for the logs to be shared.
func TestThisPC(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	clock := time.Now()
	wifi, err := (&wlanCard{}).Read(ctx)
	if err != nil && !errors.Is(err, errMissing) {
		t.Error("Wi-Fi:", err)
	}
	reach := 0
	for _, n := range wifi.Networks {
		if n.InReach {
			reach++
		}
	}
	t.Logf("Wi-Fi: %q, hidden %v, connected %v, address %v, %d in reach, %d in all, %v (%v)", wifi.Status, wifi.Hidden, wifi.Connected, wifi.Address != "", reach, len(wifi.Networks), err, time.Since(clock))
	clock = time.Now()
	cards, err := ethernetCards()
	if err != nil {
		t.Error("Ethernet:", err)
	}
	for _, card := range cards {
		t.Logf("Ethernet: plugged %v, speed %d, address %v (%v)", card.Plugged, card.Speed, card.Address != "", time.Since(clock))
	}
	clock = time.Now()
	status, devices, err := (&bluetoothRadio{}).Read(ctx)
	if err != nil && !errors.Is(err, errMissing) {
		t.Error("Bluetooth:", err)
	}
	connected := 0
	for _, d := range devices {
		if d.Connected {
			connected++
		}
	}
	t.Logf("Bluetooth: %q, %d paired, %d connected, %v (%v)", status, len(devices), connected, err, time.Since(clock))
}

// TestSearch listens to the devices around, without pairing any:
//
//	$env:BLUETOOTH_SEARCH = "1"; go test -v -run Search ./internal/connections
func TestSearch(t *testing.T) {
	if os.Getenv("BLUETOOTH_SEARCH") == "" {
		t.Skip("set BLUETOOTH_SEARCH to run it")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	var b bluetoothRadio
	most, calls := 0, 0
	if err := b.Search(ctx, func(found []Device) { most, calls = max(most, len(found)), calls+1 }); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d calls, up to %d devices with a name, %d without", calls, most, len(b.found)-most)
	for id, device := range b.found {
		pairing, err := pairingOf(device)
		if err != nil {
			t.Fatal(err)
		}
		custom, err := pairing.GetObject("get_Custom", slotPairingCustom)
		if err != nil {
			t.Fatal(err)
		}
		custom.Release()
		pairing.Release()
		if taken := b.take(addressIn(id)); taken == nil {
			t.Error("a device found is lost")
		} else {
			taken.Release()
		}
	}
	b.keep(nil)
}

func TestLayout(t *testing.T) {
	for name, sizes := range map[string][2]uintptr{
		"WLAN_INTERFACE_INFO":               {unsafe.Sizeof(wlanInterface{}), 532},
		"WLAN_AVAILABLE_NETWORK":            {unsafe.Sizeof(wlanNetwork{}), 628},
		"WLAN_PROFILE_INFO":                 {unsafe.Sizeof(wlanProfile{}), 516},
		"WLAN_RADIO_STATE":                  {unsafe.Sizeof(wlanRadios{}), 772},
		"WLAN_CONNECTION_PARAMETERS":        {unsafe.Sizeof(wlanParameters{}), 40},
		"WLAN_NOTIFICATION_DATA":            {unsafe.Sizeof(wlanNotification{}), 40},
		"WLAN_CONNECTION_NOTIFICATION_DATA": {unsafe.Offsetof(wlanConnection{}.reason), 560},
	} {
		if sizes[0] != sizes[1] {
			t.Errorf("%s: %d bytes, want %d", name, sizes[0], sizes[1])
		}
	}
}

func network(name, profile string, signal, auth, cipher, flags uint32) wlanNetwork {
	n := wlanNetwork{bssType: bssInfrastructure, signal: signal, auth: auth, cipher: cipher, flags: flags}
	n.ssid.length = uint32(copy(n.ssid.bytes[:], name))
	copy(n.profile[:], windows.StringToUTF16(profile))
	return n
}

func TestListNetworks(t *testing.T) {
	adhoc := network("Printer", "", 90, authOpen, cipherNone, 0)
	adhoc.bssType = 2
	list, known, current := listNetworks([]wlanNetwork{
		network("Home", "", 80, authRSNPSK, 4, 0),
		network("Home", "Home 2", 60, authRSNPSK, 4, networkConnected),
		network("", "", 90, authRSNPSK, 4, 0),
		adhoc,
		network("Cafe", "", 130, authOpen, cipherNone, 0),
		network("Work", "", 40, 6, 4, 0),
	}, []string{"Home 2", "Holidays"})
	want := []Network{
		{ID: "486f6d65", Name: "Home", Signal: 80, Security: SecurityKey, Known: true, InReach: true, Connected: true},
		{ID: "43616665", Name: "Cafe", Signal: 100, Security: SecurityOpen, InReach: true},
		{ID: "576f726b", Name: "Work", Signal: 40, Security: SecurityOther, InReach: true},
		{ID: "profile:Holidays", Name: "Holidays", Security: SecurityKey, Known: true},
	}
	if !slices.Equal(list, want) {
		t.Errorf("got %+v", list)
	}
	if current != "Home 2" || known["486f6d65"].profile != "Home 2" || known["profile:Holidays"].profile != "Holidays" {
		t.Errorf("current %q, known %+v", current, known)
	}
}

func TestAwait(t *testing.T) {
	for name, test := range map[string]struct {
		outcomes []wlanOutcome
		want     error
	}{
		"connected":           {[]wlanOutcome{{"Home", true, 0}}, nil},
		"another one":         {[]wlanOutcome{{"Work", true, 0}, {"Home", true, reasonNotVisible}}, Problem(OutOfReach)},
		"wrong password":      {[]wlanOutcome{{"Home", false, reasonKeyMismatch}, {"Home", true, 0x28009}}, Problem(WrongKey)},
		"works at last":       {[]wlanOutcome{{"Home", false, reasonSecurityLate}, {"Home", true, 0}}, nil},
		"password, no ending": {[]wlanOutcome{{"Home", false, reasonKeyMismatch}}, Problem(WrongKey)},
		"nothing":             {nil, Problem(OutOfReach)},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
			defer cancel()
			outcomes := make(chan wlanOutcome, 4)
			for _, o := range test.outcomes {
				outcomes <- o
			}
			if err := await(ctx, outcomes, "Home"); !errors.Is(err, test.want) {
				t.Errorf("got %v, want %v", err, test.want)
			}
		})
	}
}

func TestStatusOf(t *testing.T) {
	for want, states := range map[Status][]int32{
		StatusMissing: nil,
		StatusOn:      {stateOff, stateOn},
		StatusOff:     {stateDisabled, stateOff},
		StatusBlocked: {stateDisabled},
	} {
		if got := statusOf(states); got != want {
			t.Errorf("%v: got %q, want %q", states, got, want)
		}
	}
}

func TestDevices(t *testing.T) {
	const classic, low = "Bluetooth#Bluetooth00:11:22:33:44:55-AA:bb:cc:dd:ee:ff", "BluetoothLE#BluetoothLE00:11:22:33:44:55-aa:bb:cc:dd:ee:ff"
	if addressIn(classic) != "aa:bb:cc:dd:ee:ff" || addressIn(low) != addressIn(classic) {
		t.Error("the two kinds of one device are not together")
	}
	if !isClassic(classic) || isClassic(low) {
		t.Error("the kinds are mixed up")
	}
	if isNamed("", low) || isNamed("Bluetooth aa:bb:cc:dd:ee:ff", low) || !isNamed("Remote", low) {
		t.Error("wrong names left out")
	}
	list := add(add(nil, Device{ID: "a"}), Device{ID: "a", Name: "Remote"})
	if !slices.Equal(list, []Device{{ID: "a", Name: "Remote"}}) {
		t.Errorf("got %+v", list)
	}
}

func TestIsWired(t *testing.T) {
	real := windows.MibIfRow2{Type: typeEthernet, InterfaceAndOperStatusFlags: flagHardware, PhysicalMediumType: 14}
	virtual, phone, wifi, gone := real, real, real, real
	virtual.InterfaceAndOperStatusFlags = 0
	phone.PhysicalMediumType = mediumBluetooth
	wifi.Type = 71
	gone.OperStatus = notPresent
	if !isWired(&real) || isWired(&gone) || isWired(&virtual) || isWired(&phone) || isWired(&wifi) {
		t.Error("wrong cards")
	}
}

func TestPairingProblem(t *testing.T) {
	for status, want := range map[int32]error{0: nil, 3: nil, 9: Problem(WrongKey), 14: Problem(Cancelled), 17: Problem(Refused), 7: Problem(OutOfReach), 19: Problem(Failed)} {
		if got := pairingProblem(status); !errors.Is(got, want) {
			t.Errorf("%d: got %v, want %v", status, got, want)
		}
	}
}
