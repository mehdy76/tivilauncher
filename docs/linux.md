# TiviLauncher on Linux

## Install and use

Download `tivilauncher_<version>_amd64.deb` from the release, then:

```sh
sudo apt install ./tivilauncher_<version>_amd64.deb
```

Choose the session "TiviLauncher" on the login screen. `tivilauncher-shell install`, in
`/usr/lib/tivilauncher`, opens it by itself when the PC starts.

- **Settings:** on the TV, press Ctrl+Alt+S on a keyboard to open "Configurer TiviLauncher";
  press it again, or click the cross, to go back. On another desktop, it is in the menu of
  the applications.
- **The web browser and Twitch** need Google Chrome or Chromium, installed apart.
- **The remote:** its key codes on Linux were deduced from those on Windows, not measured.
  `tivilauncher-bridge --diagnose` tells what each button gives.
- **The microphone of the remote `2717:32B2`** is not expected to work with the BlueZ of
  Ubuntu, which leaves out the notifications that it uses. The microphone of the PC serves
  instead.
- **A black screen:** the compositor may have chosen the wrong way to draw. Set
  `TIVILAUNCHER_COMPOSITOR=xrender` (or `glx`) for the session.

## Build and test

`./build.sh` makes the package on Ubuntu 24.04, or in the image of
`packaging/linux/Dockerfile`; `packaging/linux/test-package.sh` tries it there. Tests:
`go test -tags gtk3 ./...`. The job `linux` of `.github/workflows/ci.yml` has the rest.
From Windows, `CGO_ENABLED=0` and `GOOS=linux`, `golangci-lint run --build-tags purego,gtk3`
also checks the programs with a page.

## The port

Target: Ubuntu 24.04 LTS, amd64, in an **X11 session of its own**, without a desktop
(`tivilauncher-shell` is its session program). It is also the base of a possible
distribution, so nothing may depend on GNOME or KDE. Wayland is out of scope: it does not
let a program place, stack and drive the windows of others. The goal is what Windows has.

### Rules

- One package, one API: `x_windows.go` gets a neighbour `x_linux.go` with the same exported
  names, signatures and meaning. Callers do not test the system. What both share moves to a
  file without a suffix. The behaviour on Windows does not change.
- `CGO_ENABLED=0` for everything, so that it builds from Windows as well. Only the programs
  with a page (Wails) may need cgo.
- D-Bus through `github.com/godbus/dbus/v5`, X11 through `github.com/jezek/xgb`, C libraries
  through `github.com/ebitengine/purego`. No other dependency.
- What a machine lacks (no Bluetooth, no NetworkManager, no battery) gives an error or an
  empty state, never a crash, as on Windows.
- A program that is run gets its arguments as a list, never through a shell.

### Choices

| Windows | Linux |
| --- | --- |
| `%APPDATA%\TiviLauncher` | `$XDG_CONFIG_HOME/TiviLauncher` (`~/.config`) |
| `%LOCALAPPDATA%\TiviLauncher` | `$XDG_DATA_HOME/TiviLauncher` (`~/.local/share`), not the cache: it holds accounts |
| Folder of the programs | `/usr/lib/tivilauncher` |
| Named event, named mutex | Socket and `flock` in `$XDG_RUNTIME_DIR/tivilauncher` |
| DPAPI | AES-GCM, with a random key of the user, mode 0600, mixed with `/etc/machine-id` |
| `HWND` as `uintptr` | X11 window identifier as `uintptr` |
| Job object | A keeper: our program started again above the application, with `PR_SET_CHILD_SUBREAPER` |
| Scheduled task of the bridge | `tivilauncher-shell` runs it, and starts it again |
| `SendInput` | XTEST |
| `RegisterHotKey` | `XGrabKey`, by key code |
| Raw input, WH_KEYBOARD_LL, ETW | evdev (`/dev/input/event*`, `EVIOCGRAB`) |
| Keys sent by the bridge | A uinput keyboard |
| XInput | evdev |
| Media sessions | MPRIS |
| Core Audio | The PulseAudio protocol, which PipeWire speaks |
| WLAN, radios, Ethernet | NetworkManager |
| Bluetooth, microphone of the remote | BlueZ (GATT) |
| Sleep, restart, shut down | logind |
| WebView2 of our own pages (Wails) | WebKitGTK, with GTK 3: `-tags "production gtk3"`. The GTK 4 build of Wails cannot place a window nor keep it above |
| WebView2 of the web browser and of the Twitch streams | Chrome or Chromium, driven by the same DevTools protocol over `--remote-debugging-pipe`, which WebKitGTK does not have. Its window is placed inside ours. For Twitch as well: WebKitGTK would not start a stream with its sound |
| Installer, signed update | A `.deb`, with systemd, udev and X session files |

The contract between the remote and the launcher stays: Home F24, Power F23, microphone F21,
Home held F20. Their X11 key codes are the evdev codes plus 8: 202, 201, 199, 198. They are
grabbed by code, because the usual keymap gives F20 to F23 other names.

The folders come from `internal/folders`: `Config()` and `Data()`, both `(string, error)`,
without the final `TiviLauncher`.

Access to `/dev/input` and `/dev/uinput` comes from udev rules with `uaccess`. No program
runs as root, except the installation of updates.
