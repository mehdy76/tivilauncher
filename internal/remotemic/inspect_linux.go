package remotemic

import (
	"context"
	"strings"
)

// Inspect lists the services of the Xiaomi remotes, and any voice service. It
// only reads what BlueZ has in memory, and sends nothing to the remote. BlueZ may
// leave out the services that it uses itself, such as the keys.
func Inspect() ([]Service, error) {
	ctx, cancel := context.WithTimeout(context.Background(), openTime)
	defer cancel()
	bus, err := connect(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = bus.Close() }()
	found, err := list(ctx, bus)
	if err != nil {
		return nil, err
	}
	var out []Service
	for _, path := range found.with(serviceInterface) {
		id := found.text(path, serviceInterface, "UUID")
		if id != voiceService && !found.isXiaomi(found.parent(path, serviceInterface, "Device")) {
			continue
		}
		s := Service{UUID: id, Voice: id == voiceService}
		for _, value := range found.with(valueInterface) {
			if found.parent(value, valueInterface, "Service") == path {
				flags, _ := found[value][valueInterface]["Flags"].Value().([]string)
				s.Characteristics = append(s.Characteristics, Characteristic{
					UUID:       short(found.text(value, valueInterface, "UUID")),
					Properties: strings.ReplaceAll(strings.Join(flags, ", "), "-", " "),
				})
			}
		}
		out = append(out, s)
	}
	return out, nil
}

// short shortens the identifiers of the Bluetooth standard, as Windows does: 2a19.
func short(uuid string) string {
	if number, ok := strings.CutSuffix(uuid, bluetoothBaseUUID); ok {
		return strings.TrimPrefix(number, "0000")
	}
	return uuid
}
