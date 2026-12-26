package remotemic

import (
	"strings"

	"golang.org/x/sys/windows"
)

// Service is a GATT service of a remote, as Windows remembers it.
type Service struct {
	UUID            string
	Voice           bool  // the one of the microphone
	Err             error // Windows keeps the service to itself
	Characteristics []Characteristic
}

// Characteristic is one value of a service.
type Characteristic struct {
	UUID       string
	Properties string // such as "read, notify"
}

// Inspect lists the services of the Xiaomi remotes, and any voice service. It
// only reads what Windows has in memory, and sends nothing to the remote.
func Inspect() ([]Service, error) { return inspect(isXiaomi) }

func inspect(wanted func(path string) bool) ([]Service, error) {
	paths, err := servicePaths()
	if err != nil {
		return nil, err
	}
	var out []Service
	for _, path := range paths {
		id := pathUUID(path)
		if !wanted(path) && id != voiceService {
			continue
		}
		s := Service{UUID: id, Voice: id == voiceService}
		s.Characteristics, s.Err = inspectService(path)
		out = append(out, s)
	}
	return out, nil
}

// pathUUID is the first UUID of a path, in lower case.
func pathUUID(path string) string {
	_, after, _ := strings.Cut(strings.ToLower(path), "{")
	id, _, _ := strings.Cut(after, "}")
	return id
}

func inspectService(path string) ([]Characteristic, error) {
	h, err := openPath(path, windows.GENERIC_READ)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(h)
	all, err := services(h)
	if err != nil {
		return nil, err
	}
	var out []Characteristic
	for i := range all {
		list, err := characteristics(h, &all[i])
		if err != nil {
			return out, err
		}
		for _, c := range list {
			out = append(out, Characteristic{UUID: c.id.String(), Properties: c.properties()})
		}
	}
	return out, nil
}

func (c characteristic) properties() string {
	var names []string
	for _, p := range []struct {
		set  byte
		name string
	}{
		{c.read, "read"}, {c.write, "write"}, {c.writeWithoutResponse, "write without response"},
		{c.notify, "notify"}, {c.indicate, "indicate"},
	} {
		if p.set != 0 {
			names = append(names, p.name)
		}
	}
	return strings.Join(names, ", ")
}
