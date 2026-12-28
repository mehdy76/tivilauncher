package shell

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"tivilauncher/internal/atomicfile"
)

// sessionName is the one of /usr/share/xsessions/tivilauncher.desktop.
const sessionName = "tivilauncher"

// Files of the system.
const (
	stateFile     = "/var/lib/tivilauncher/autologin.json"
	chosenFile    = "/etc/X11/default-display-manager"
	lightdmDir    = "/etc/lightdm/lightdm.conf.d"
	lightdmFile   = lightdmDir + "/90-tivilauncher.conf"
	lightdmMain   = "/etc/lightdm/lightdm.conf" // read last
	gdmFile       = "/etc/gdm3/custom.conf"
	gdmSection    = "daemon"
	gdmUser       = "AutomaticLogin"
	gdmEnable     = "AutomaticLoginEnable"
	lightdmUser   = "autologin-user"
	lightdmHeader = "# By \"tivilauncher-shell install\"; \"tivilauncher-shell uninstall\" removes it.\n"
)

type loginScreen string

const (
	lightDM loginScreen = "lightdm"
	gdm     loginScreen = "gdm3"
)

func (l loginScreen) String() string {
	return map[loginScreen]string{lightDM: "LightDM", gdm: "GDM"}[l]
}

// machine is where the files are: tests have their own.
type machine struct {
	root string
	// session changes the one that GDM opens for an account, and returns the former.
	session func(user string, wanted session) (session, error)
}

var system = machine{root: "/", session: accountsService}

func (m machine) path(name string) string { return filepath.Join(m.root, name) }

// session is what AccountsService remembers of an account.
type session struct {
	Name string `json:"name"`
	Type string `json:"type"` // x11 or wayland
}

// autologin tells what was changed, for all of it to be undone.
type autologin struct {
	User   string      `json:"user"`
	Screen loginScreen `json:"screen"`
	// Lines are those of gdmFile before, by key, null for one that was not there.
	Lines   map[string]*string `json:"lines,omitempty"`
	Session *session           `json:"session,omitempty"`
}

// read returns nil when automatic login is off.
func (m machine) read() (*autologin, error) {
	data, err := os.ReadFile(m.path(stateFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	state := &autologin{}
	return state, json.Unmarshal(data, state)
}

func (m machine) write(state *autologin) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(m.path(stateFile)), 0o755); err != nil {
		return err
	}
	return writeShared(m.path(stateFile), data)
}

// loginScreen is the one that this PC starts, whatever others are installed.
func (m machine) loginScreen() (loginScreen, error) {
	data, err := os.ReadFile(m.path(chosenFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	screen := loginScreen(filepath.Base(strings.TrimSpace(string(data))))
	if screen != lightDM && screen != gdm {
		return "", ErrNoLoginScreen
	}
	return screen, nil
}

// enable logs user in when the PC starts. It writes down how to undo that first: a
// failure on the way leaves something to undo.
func (m machine) enable(user string) error {
	if strings.ContainsAny(user, "\r\n=[]") || user == "" {
		return fmt.Errorf("%q is not an account", user)
	}
	switch state, err := m.read(); {
	case err != nil:
		return err
	case state != nil && state.User == user:
		return nil
	case state != nil:
		return fmt.Errorf("%w: %s is already logged in to TiviLauncher when the PC starts", ErrOtherShell, state.User)
	}
	screen, err := m.loginScreen()
	if err != nil {
		return err
	}
	state := &autologin{User: user, Screen: screen}
	if screen == lightDM {
		err = m.enableLightDM(state)
	} else {
		err = m.enableGDM(state)
	}
	if err != nil {
		return errors.Join(err, m.undo(state))
	}
	return nil
}

func (m machine) enableLightDM(state *autologin) error {
	files, err := filepath.Glob(m.path(lightdmDir) + "/*.conf")
	if err != nil {
		return err
	}
	for _, file := range append(files, m.path(lightdmMain)) {
		lines, err := readLines(file)
		if err != nil {
			return err
		}
		for _, line := range lines {
			key, value, _ := strings.Cut(line, "=")
			value = strings.TrimSpace(value)
			// The main file would win over ours, even for the same account.
			if strings.TrimSpace(key) == lightdmUser && value != "" && (value != state.User || file == m.path(lightdmMain)) {
				return fmt.Errorf("%w: %s already logs %s in; remove its autologin lines first", ErrOtherShell, file, value)
			}
		}
	}
	if err := m.write(state); err != nil {
		return err
	}
	if err := os.MkdirAll(m.path(lightdmDir), 0o755); err != nil {
		return err
	}
	return writeShared(m.path(lightdmFile), []byte(lightdmHeader+"[Seat:*]\n"+lightdmUser+"="+state.User+
		"\nautologin-user-timeout=0\nautologin-session="+sessionName+"\n"))
}

func (m machine) enableGDM(state *autologin) error {
	lines, err := readLines(m.path(gdmFile))
	if err != nil {
		return err
	}
	if current, on := valueOf(lines, gdmUser), valueOf(lines, gdmEnable); current != "" && current != state.User && strings.EqualFold(on, "true") {
		return fmt.Errorf("%w: %s already logs %s in; turn that off first", ErrOtherShell, m.path(gdmFile), current)
	}
	// GDM opens the session that was last used.
	before, err := m.session(state.User, session{})
	if err != nil {
		return err
	}
	state.Session, state.Lines = &before, make(map[string]*string)
	for _, key := range []string{gdmEnable, gdmUser} {
		state.Lines[key] = nil
		if i := indexOf(lines, key); i >= 0 {
			line := lines[i]
			state.Lines[key] = &line
		}
	}
	if err := m.write(state); err != nil {
		return err
	}
	if _, err := m.session(state.User, session{Name: sessionName, Type: "x11"}); err != nil {
		return err
	}
	for key, value := range map[string]string{gdmEnable: "true", gdmUser: state.User} {
		line := key + "=" + value
		lines = put(lines, key, &line)
	}
	return writeShared(m.path(gdmFile), []byte(strings.Join(lines, "\n")+"\n"))
}

// disable undoes enable. It succeeds when there is nothing to undo.
func (m machine) disable() error {
	state, err := m.read()
	if err != nil || state == nil {
		return err
	}
	return m.undo(state)
}

func (m machine) undo(state *autologin) error {
	if state.Screen == lightDM {
		if err := ignoreMissing(os.Remove(m.path(lightdmFile))); err != nil {
			return err
		}
	}
	if state.Screen == gdm && state.Lines != nil {
		lines, err := readLines(m.path(gdmFile))
		if err != nil {
			return err
		}
		// Somebody may have chosen another account since.
		if valueOf(lines, gdmUser) == state.User {
			for key, line := range state.Lines {
				lines = put(lines, key, line)
			}
			if err := writeShared(m.path(gdmFile), []byte(strings.Join(lines, "\n")+"\n")); err != nil {
				return err
			}
		}
		if state.Session != nil && state.Session.Name != "" {
			// The account may be gone, and it can choose on the login screen.
			_, _ = m.session(state.User, *state.Session)
		}
	}
	return ignoreMissing(os.Remove(m.path(stateFile)))
}

// readLines returns nothing for a file that is not there.
func readLines(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) || len(data) == 0 {
		return nil, ignoreMissing(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n"), err
}

// indexOf finds a key in the section of gdmFile that matters, or returns -1.
func indexOf(lines []string, key string) int {
	section := ""
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			section = strings.Trim(line, "[]")
		}
		if name, _, ok := strings.Cut(line, "="); ok && section == gdmSection && strings.TrimSpace(name) == key {
			return i
		}
	}
	return -1
}

func valueOf(lines []string, key string) string {
	i := indexOf(lines, key)
	if i < 0 {
		return ""
	}
	_, value, _ := strings.Cut(lines[i], "=")
	return strings.TrimSpace(value)
}

// put replaces the line of a key, adds it, or removes it when it is nil.
func put(lines []string, key string, line *string) []string {
	i := indexOf(lines, key)
	switch {
	case i >= 0 && line == nil:
		return slices.Delete(lines, i, i+1)
	case i >= 0:
		lines[i] = *line
		return lines
	case line == nil:
		return lines
	}
	section := slices.IndexFunc(lines, func(l string) bool { return strings.TrimSpace(l) == "["+gdmSection+"]" })
	if section < 0 {
		return append(lines, "["+gdmSection+"]", *line)
	}
	return slices.Insert(lines, section+1, *line)
}

// writeShared replaces a file that every account can read.
func writeShared(path string, data []byte) error {
	if err := atomicfile.Write(path, data); err != nil {
		return err
	}
	return os.Chmod(path, 0o644)
}

func ignoreMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// accountsService changes the session of an account, unless wanted is empty, and returns
// the former one.
func accountsService(user string, wanted session) (before session, err error) {
	const name, face = "org.freedesktop.Accounts", "org.freedesktop.Accounts.User"
	bus, err := dbus.ConnectSystemBus()
	if err != nil {
		return before, err
	}
	defer bus.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var path dbus.ObjectPath
	if err := bus.Object(name, "/org/freedesktop/Accounts").
		CallWithContext(ctx, name+".FindUserByName", 0, user).Store(&path); err != nil {
		return before, fmt.Errorf("the account in AccountsService: %w", err)
	}
	object := bus.Object(name, path)
	for property, value := range map[string]*string{"Session": &before.Name, "SessionType": &before.Type} {
		if err := object.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, face, property).Store(value); err != nil {
			return before, err
		}
	}
	if wanted.Name == "" {
		return before, nil
	}
	return before, errors.Join(object.CallWithContext(ctx, face+".SetSession", 0, wanted.Name).Err,
		object.CallWithContext(ctx, face+".SetSessionType", 0, wanted.Type).Err)
}
