package cast

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"
)

// AirPlay is UxPlay, which receives the screen of an iPhone, an iPad or a Mac. exe is its
// program, name what the device shows, and register the file where it keeps the devices
// that typed a code, or nothing to let them all in without one. env is the environment, and cache a file for what GStreamer knows.
// addresses are those of this PC on the networks where devices should see it.
func AirPlay(exe, name, register, cache string, addresses, env []string) Program {
	args := []string{"-n", name, "-nh", "-m", identity(name)}
	if register != "" {
		// Each new device gets a code of its own, and is then remembered.
		args = append(args, "-pin", "-reg", register)
	}
	return Program{
		Exe: exe,
		Args: append(args,
			// The sound waits 80 ms, and the picture as much: without a reserve, it stutters
			// over the Wi-Fi.
			"-vsync", "80", "-s", "1920x1080@60", "-fps", "60", "-nofreeze",
			"-vd", "d3d11h264dec", "-vs", "d3d11videosink ts-offset=80000000", "-as", "wasapi2sink",
			// For the Player.
			"-md", textFile, "-ca", coverFile, "-dacp", remoteFile,
		),
		// Of our patch, see packaging/uxplay. Empty, it chooses a network by itself.
		Env:   append(gstreamer(env, cache), "UXPLAY_MDNS_IPV4="+strings.Join(addresses, ",")),
		Parse: parseAirPlay,
	}
}

// identity is how devices recognise the TV, written like the address of a network card.
// UxPlay would take that of the first card, which is not always the same one.
func identity(name string) string {
	sum := sha256.Sum256([]byte("TiviLauncher AirPlay " + name))
	return fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x", sum[0]&^1|2, sum[1], sum[2], sum[3], sum[4], sum[5])
}

// gstreamer leaves out what would lead UxPlay to the plugins, or to the options, of
// another installation.
func gstreamer(env []string, cache string) []string {
	kept := make([]string, 0, len(env)+1)
	for _, line := range env {
		name, _, _ := strings.Cut(line, "=")
		name = strings.ToUpper(name)
		if strings.HasPrefix(name, "GST_") || name == "HOME" || name == "XDG_CONFIG_HOMEDIR" || name == "UXPLAYRC" {
			continue
		}
		kept = append(kept, line)
	}
	return append(kept, "GST_REGISTRY="+cache)
}

var airPlayCode = regexp.MustCompile(`^\*\*\* CLIENT MUST NOW ENTER PIN = "(\d{4})"`)

// parseAirPlay only looks at how lines start: the name of a device may say anything.
func parseAirPlay(line string) (State, bool) {
	if code := airPlayCode.FindStringSubmatch(line); code != nil {
		return State{Status: Asking, Code: code[1]}, true
	}
	switch {
	case strings.HasPrefix(line, "Initialized server socket(s)"), strings.HasPrefix(line, "registered new client:"):
		return State{Status: Waiting}, true
	case strings.HasPrefix(line, "Begin streaming to GStreamer video pipeline"):
		return State{Status: Showing}, true
	}
	return State{}, false
}

// Miracast is cmd/tivilauncher-miracast. forget makes every device ask for a code again, and
// open lets them all in without one.
func Miracast(exe, name string, forget, open bool) Program {
	p := Program{Exe: exe, Args: []string{"--name=" + name}, Parse: ParseLine}
	if open {
		p.Args = append(p.Args, "--open")
	}
	if forget {
		p.Once = []string{"--forget"}
	}
	return p
}

// Line is how our own receiver says a state.
func Line(s State) string {
	return strings.TrimSpace("cast " + string(s.Status) + " " + s.Code + s.Reason)
}

var word = regexp.MustCompile(`^[a-z0-9]{1,16}$`)

// ParseLine understands Line.
func ParseLine(line string) (State, bool) {
	words := strings.Fields(line)
	if len(words) < 2 || len(words) > 3 || words[0] != "cast" {
		return State{}, false
	}
	s, more := State{Status: Status(words[1])}, ""
	if len(words) == 3 {
		if more = words[2]; !word.MatchString(more) {
			return State{}, false
		}
	}
	switch s.Status {
	case Asking:
		s.Code = more
		return s, more != ""
	case Failed:
		s.Reason = more
		return s, true
	case Waiting, Showing:
		return s, more == ""
	}
	return State{}, false
}
