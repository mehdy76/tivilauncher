package webview

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"tivilauncher/internal/atomicfile"
)

// programs are the browsers that will do, the best first: those of Google come with the
// codecs of films, and run without the confinement of a snap.
var programs = []string{"google-chrome-stable", "google-chrome", "chromium", snapChromium}

const snapChromium = "/snap/bin/chromium"

// errNoBrowser is what the user must do something about.
var errNoBrowser = errors.New("no browser: install Google Chrome (google-chrome-stable) or Chromium")

// errBusy is a data folder that another browser has.
var errBusy = errors.New("the browser of the last time has not ended yet")

// Busy tells that the browser of the last time still has the data folder: it leaves soon.
func Busy(err error) bool { return errors.Is(err, errBusy) }

// findProgram returns the browser to run, and whether it is a snap.
func findProgram(look func(string) (string, error)) (path string, snap bool, err error) {
	for _, name := range programs {
		path, err := look(name)
		if err != nil {
			continue
		}
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			continue
		}
		// All the commands of snaps are links to one program.
		return path, strings.HasPrefix(path, "/snap/") || filepath.Base(real) == "snap", nil
	}
	return "", false, errNoBrowser
}

// profileFolder is where the browser keeps its data. A snap may not see the hidden folders
// of the user, such as ~/.local, but has one of its own.
func profileFolder(dataDir string, snap bool) (string, error) {
	if !snap {
		return dataDir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "snap", "chromium", "common", "tivilauncher", filepath.Base(dataDir)), nil
}

// free makes sure that no other browser has the folder: Chrome would open its window in
// that one and leave. It removes what one that did not end well has left.
func free(profile string) error {
	lock := filepath.Join(profile, "SingletonLock")
	owner, err := os.Readlink(lock) // "name of the machine-process"
	if err != nil {
		return nil // no lock
	}
	pid, err := strconv.Atoi(owner[strings.LastIndexByte(owner, '-')+1:])
	if err == nil && pid > 0 && !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) && isBrowser(pid) {
		return errBusy
	}
	return os.Remove(lock)
}

// isBrowser tells a browser from a program that got the number of one since.
func isBrowser(pid int) bool {
	command, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "cmdline"))
	return err != nil || strings.Contains(string(command), "--user-data-dir=")
}

// foreign are the schemes that open other programs. Chrome asks in a window that the
// remote cannot answer, unless it was told no before.
var foreign = []string{
	"mailto", "tel", "sms", "callto", "facetime", "geo", "maps", "webcal", "news", "nntp", "ftp", "sftp", "ssh", "telnet", "smb",
	"irc", "ircs", "xmpp", "magnet", "ed2k", "apt", "snap", "appstream", "flatpak", "steam", "vlc", "rtsp", "rtmp", "mms", "spotify", "itms", "itmss", "itms-apps",
	"whatsapp", "tg", "sgnl", "skype", "zoommtg", "msteams", "slack", "discord", "twitch", "intent", "market", "vscode", "bitcoin", "fb-messenger",
}

// denied are the permissions that a page may ask for, as the settings name them.
var denied = []string{
	"ar", "automatic_downloads", "bluetooth_guard", "bluetooth_scanning", "clipboard", "file_system_read_guard", "file_system_write_guard",
	"geolocation", "hid_guard", "idle_detection", "local_fonts", "local_network_access", "media_stream_camera", "media_stream_mic", "midi", "midi_sysex",
	"notifications", "payment_handler", "popups", "register_protocol_handler", "sensors", "serial_guard", "usb_guard", "vr", "window_placement",
}

// settle writes the settings of the browser that no option gives, among those it keeps.
func settle(profile string, o Options) error {
	path := filepath.Join(profile, "Default", "Preferences")
	all := make(map[string]any)
	if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &all) != nil {
		all = make(map[string]any) // Chrome would not read it either
	}
	const block = 2
	contents, schemes := make(map[string]any), make(map[string]any)
	for _, name := range denied {
		contents[name] = block
	}
	for _, name := range foreign {
		schemes[name] = true
	}
	for name, value := range map[string]any{
		// The window manager then draws the frame, that is, nothing: see window_linux.go.
		"browser.custom_chrome_frame":               false,
		"browser.show_home_button":                  false,
		"profile.exit_type":                         "Normal", // or it offers to restore the pages
		"profile.default_content_setting_values":    contents,
		"hardware.audio_capture_enabled":            false,
		"hardware.video_capture_enabled":            false,
		"hardware.screen_capture_enabled":           false, // Chrome asks which screen in a window of its own
		"profile.password_manager_enabled":          false,
		"profile.password_manager_leak_detection":   false,
		"credentials_enable_service":                false,
		"credentials_enable_autosignin":             false,
		"autofill.profile_enabled":                  false,
		"autofill.credit_card_enabled":              false,
		"payments.can_make_payment_enabled":         false,
		"translate.enabled":                         false,
		"printing.enabled":                          false,
		"signin.allowed":                            false,
		"safebrowsing.enabled":                      true, // as SmartScreen
		"alternate_error_pages.enabled":             false,
		"download.prompt_for_download":              false,
		"protocol_handler.excluded_schemes":         schemes,
		"extensions.ui.developer_mode":              o.Extensions, // or Chrome runs none of ours
		"custom_handlers.enabled":                   false,
		"bookmark_bar.show_on_all_tabs":             false,
		"intl.accept_languages":                     languages(o.Language),
		"intl.selected_languages":                   languages(o.Language),
		"net.network_prediction_options":            block, // pages opened before they are asked for
		"privacy_sandbox.m1.topics_enabled":         false,
		"privacy_sandbox.m1.fledge_enabled":         false,
		"privacy_sandbox.m1.ad_measurement_enabled": false,
		"privacy_sandbox.m1.prompt_suppressed":      1,
	} {
		set(all, strings.Split(name, "."), value)
	}
	data, err := json.Marshal(all)
	if err != nil {
		return err
	}
	return atomicfile.Write(path, data)
}

func set(in map[string]any, path []string, value any) {
	for _, name := range path[:len(path)-1] {
		next, ok := in[name].(map[string]any)
		if !ok {
			next = make(map[string]any)
			in[name] = next
		}
		in = next
	}
	in[path[len(path)-1]] = value
}

func languages(first string) string {
	switch {
	case first == "" || strings.HasPrefix(first, "en"):
		return "en-US,en"
	case len(first) == 2:
		return first + "-" + strings.ToUpper(first) + "," + first + ",en-US,en"
	}
	return first + "," + first[:2] + ",en-US,en"
}

// split cuts a command line as Windows does, for what we write: words, and quotes that
// hold spaces.
func split(arguments string) (words []string) {
	var word strings.Builder
	quoted, some := false, false
	end := func() {
		if some {
			words = append(words, word.String())
		}
		word.Reset()
		some = false
	}
	for _, r := range arguments {
		switch {
		case r == '"':
			quoted, some = !quoted, true
		case r == ' ' && !quoted:
			end()
		default:
			word.WriteRune(r)
			some = true
		}
	}
	end()
	return words
}

const densityOption = "--force-device-scale-factor="

// options are those of the browser. The sandbox stays on, whatever happens.
func options(profile, class string, o Options) []string {
	list := []string{
		"--remote-debugging-pipe", // file descriptors 3 and 4, which nothing else can reach
		"--user-data-dir=" + profile,
		"--app=" + firstPage,
		// Without the messages that no button of a remote closes, and without any for the
		// pages that fill the screen.
		"--kiosk",
		"--class=" + class,
		"--ozone-platform=x11",
		"--no-first-run", "--no-default-browser-check", "--noerrdialogs", "--hide-crash-restore-bubble",
		"--disable-sync", "--no-pings", "--no-service-autorun",
		// A keyring would ask for its password in a window.
		"--password-store=basic",
		// Pages must open where they are asked to, once, and be drawn whatever is above.
		"--disable-features=Prerender2,GlobalMediaControls,MediaRouter,Translate,CalculateNativeWinOcclusion",
		"--disable-backgrounding-occluded-windows", "--disable-renderer-backgrounding",
	}
	if o.Language != "" {
		list = append(list, "--lang="+o.Language)
	}
	if o.Muted {
		list = append(list, "--mute-audio")
	}
	if o.Extensions {
		list = append(list, "--enable-unsafe-extension-debugging")
	} else {
		list = append(list, "--disable-extensions")
	}
	extra := split(o.Arguments)
	list = append(list, extra...)
	if density(extra) == 0 {
		list = append(list, densityOption+"1") // whatever the settings of the desktop say
	}
	return list
}

// density is how many pixels of the screen Chrome is told to make one of its own of.
func density(arguments []string) float64 {
	for _, argument := range arguments {
		if text, found := strings.CutPrefix(argument, densityOption); found {
			if value, err := strconv.ParseFloat(text, 64); err == nil && value > 0 {
				return value
			}
		}
	}
	return 0
}

// chrome is a browser that runs. It ends once its pipes are closed, and so with this
// program, however that one ends.
type chrome struct {
	cmd     *exec.Cmd
	class   string // of its windows
	in      io.ReadCloser
	out     io.WriteCloser
	profile string
	snap    bool
}

func start(o Options) (*chrome, error) {
	path, snap, err := findProgram(exec.LookPath)
	if err != nil {
		return nil, err
	}
	profile, err := profileFolder(o.DataDir, snap)
	if err != nil {
		return nil, err
	}
	if err := free(profile); err != nil {
		return nil, err
	}
	if err := settle(profile, o); err != nil {
		return nil, err
	}
	theirIn, ourOut, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	ourIn, theirOut, err := os.Pipe()
	if err != nil {
		_, _ = theirIn.Close(), ourOut.Close()
		return nil, err
	}
	c := &chrome{class: "tivilauncher-page-" + strings.ToLower(rand.Text()), in: ourIn, out: ourOut, profile: profile, snap: snap}
	c.cmd = exec.Command(path, options(profile, c.class, o)...)
	c.cmd.ExtraFiles = []*os.File{theirIn, theirOut} // 3 and 4
	c.cmd.Env = append(os.Environ(), "LANGUAGE="+o.Language)
	err = c.cmd.Start()
	_, _ = theirIn.Close(), theirOut.Close()
	if err != nil {
		_, _ = ourIn.Close(), ourOut.Close()
		return nil, fmt.Errorf("start %s: %w", path, err)
	}
	go func() { _ = c.cmd.Wait() }()
	return c, nil
}
