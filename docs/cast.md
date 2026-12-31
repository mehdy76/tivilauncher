# Cast to the TV

"Cast to the TV", in the settings, lets a device show its screen on the TV. Both ways are
off until the user turns them on.

| Option | Devices | What receives |
| --- | --- | --- |
| AirPlay | iPhone, iPad, Mac: Screen Mirroring | UxPlay, downloaded the first time (72 MB) |
| Miracast | Android phones that have it, like Samsung's (Smart View); Windows PCs (Windows + K) | `tivilauncher-miracast`, with the receiver of Windows |

A device sees `TiviLauncher (NAME-OF-THE-PC)`. The first time, it must type a code that the
TV shows, over any application. It is then remembered; "Forget the devices" undoes that.

Not tried yet: Miracast with a real device. Its window, its picture and its start were
tried on Windows 11, the rest only by the tests.

## What shows

On the home screen, the picture takes the whole screen. Over an application, it goes to
the corner instead, as nobody at the TV may have asked for it. It is then an application
like the others: Home, the list of what is open, the corner and "Close" work the same.
The PC does not sleep while it can be seen.

- Each has a tile, which tells how to use it and turns it on. While a device shows its
  screen, the tile goes to the picture.
- "Ask for a code", for each: a new device types it once, and is then remembered. Without
  it, AirPlay lets in any device of the network, and Miracast any device within reach of
  the Wi-Fi.
- AirPlay with only sound shows the cover, the title and the time, with buttons to pause and
  to change the title. This screen opens by itself on the home screen only; elsewhere the
  music is just heard. Back leaves it, and the tile of AirPlay comes back to it.
- This music is an open application too, on the TV and on the phone: its card has the cover.
  "Reduce" pauses it, "Close" sends the device away, by starting UxPlay again. Without a
  window, it cannot go to a corner. An application that takes the screen pauses it, and
  choosing the music plays it again.
- Films of most paid services stay black: they refuse to be copied.
- iPhones do not have Miracast, nor do the Pixels, which use Google Cast.

## How it works

`internal/cast` keeps a receiver running and reads the lines that it writes. When one
ends, it is started again, less and less often if it fails. Receivers die with the
launcher (`internal/job`). `cmd/tivilauncher/cast_windows.go` follows their window once
it opens (`apps.Manager.Adopt`), takes its borders away and gives it a place.

### AirPlay

[UxPlay](https://github.com/FDH2/UxPlay) is under the GPL: a program of its own, never
shipped with TiviLauncher. Its package goes in `%LOCALAPPDATA%\TiviLauncher\uxplay`,
after its size and its hash were checked. Turning the option on asks for an
administrator once, for a rule of the firewall: this program only, from the home network
only. If refused, Windows may stop the devices.

UxPlay only looks for the network when it starts. So it is started again when the address
of the PC changes, comes late, or once the PC wakes up. When no device can see it, because
of the firewall or of a network that Windows takes for public, its line and its tile say so.

Music comes without a window. UxPlay writes the titles (`-md`), the cover (`-ca`) and the key
of the device (`-dacp`) in files next to its program, which `cast.Player` reads; the time
comes from its lines, and stops when the music is paused. The buttons go to the device
itself with DACP (`internal/cast/remote.go`): it is found on the network by its key
(`_dacp._tcp`), then takes orders over HTTP. Not tried yet with a real iPhone.

To change the package: edit `packaging/uxplay/build.sh`, push a tag like `uxplay-1.74-2`,
which builds it and publishes it with its source, then put its version, its size and its
hash in `internal/extras/cast.go`. `bind-interface.patch` makes it announce itself on
several networks, given in `UXPLAY_MDNS_IPV4`, each with the address of the PC there. By
default these are all those of the PC; "AirPlay: network", in the settings, keeps one.

### Miracast

It goes from device to device over Wi-Fi Direct. So the Wi-Fi of the PC must be on, even
with a cable, and its card must support it: `netsh wlan show drivers` says so under
"Wireless Display Supported". Nothing to open in the firewall.

`tivilauncher-miracast --try=file:///C:/film.mp4` shows a video in its window, to look at
the picture without a device.

## Simulator

`?screen=settings&airplay=asking` shows a code. The states are those of `CastReceiver` in
`frontend/src/types.ts`, with a reason after a colon: `miracast=failed:wifi`.

`?screen=airplay&airplay=waiting&music=1` shows music; also `music=paused`, `live`, `nocover`
or `noremote`, and `&deaf` for a phone that does not answer.
