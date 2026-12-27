# Settings on the TV

Power menu > Settings: eight menus, the options of each, then the values of an option.
OK or right goes down, Back or left goes up. The settings window of the PC,
`tivilauncher-config`, names and sorts its groups the same way.

| Menu | Options |
|---|---|
| Appearance and language | theme, home screen layout, animations, display size, transparency of the small pictures, highlight, language, screensaver and its delay |
| Home and applications | applications shown ([Steam](steam.md) included), content of Discover, town for the weather and what the home screen tells of it |
| Accounts and services | YouTube, Twitch, its streams and their cards in the open applications, Jellyfin and its server, qBittorrent, Seerr |
| Voice and assistant | who answers, with which model, the voice |
| News and browser | news sources, advertisements, search engine |
| Remote and keyboard | phone, on-screen keyboard |
| Network and Bluetooth | Wi-Fi, Ethernet, Bluetooth |
| System | update, stats for nerds |

Animations follow the “Animation effects” of Windows, which many TV PCs have turned off:
the line then says so. `Always` shows the transitions nonetheless, `Reduced` removes them.
The player and the menus of the browser follow Windows only.

## Checklist

- [ ] Each menu tells its state, and the line at the bottom what is inside.
- [ ] Theme: the arrows change nothing, OK applies, and it is kept after a restart.
- [ ] Animations: with those of Windows off, `Always` brings the transitions back at once,
      and it is kept after a restart.
- [ ] Highlight: OK changes the frame and the halo of the line at once, and the menus of the
      player and of the browser when they next open.
- [ ] Voice: OK says a sentence with the chosen voice.
- [ ] Twitch account, OK, OK: still signed in. OK, Right, OK: signed out.
- [ ] Applications, town, phone, server, news sources, stats: Back returns to the same line.
- [ ] Wi-Fi: turning it off, disconnecting and forgetting ask first, with Cancel focused.
- [ ] Wi-Fi: a wrong password says so, and the PC returns to the network it was on.
- [ ] Bluetooth: a keyboard shows its code here, a phone asks to compare one.
- [ ] Without a Wi-Fi card, a network port or Bluetooth, its screen says so.
- [ ] Over a video, the panel floats, and Back at the first level returns to it.
- [ ] Mouse: a click opens or applies, a click on the path or the right button goes up.

## Network and Bluetooth

`internal/connections` looks at the hardware every 3 seconds, and only while the settings or
one of these three screens show. Wi-Fi goes through `wlanapi.dll`; the switches of the radios
and all of the Bluetooth through WinRT, called by hand with `internal/winrt`.

- **Hidden networks.** Windows 11 hides the networks in reach, and the name of the one in use,
  while location is off (Settings > Privacy & security > Location, with its line for desktop
  apps). The launcher says so and changes nothing. The networks that Windows knows are still
  listed, and can be joined or forgotten.
- **Passwords.** A Wi-Fi password goes from the page to Windows, which encrypts it. It is
  not in the log, the snapshots, `launcher.json` or on the phones.
- **A failed connection** leaves no trace: a new network is removed, a known one gets its old
  password back, and the PC returns to the network it was on.
- **Not from here:** networks with an account (802.1X) or WEP, networks that hide their name,
  and turning a wired card on or off, which needs an administrator.
- **Bluetooth** lists what has a name. The search lasts 40 seconds, and stops with the screen.

Simulator: `?screen=wifi`, `ethernet` or `bluetooth`, and the states in
`frontend/src/screens/connections.dev.ts`. `go test ./internal/connections` only reads the PC;
with `BLUETOOTH_SEARCH=1` it also listens for devices around.

## Going back to an older version

A newer version reads the file of an older one, and adds the new applications after the
others. An older version refuses what it does not know. Before its first change, the
launcher copies `launcher.json` to `launcher.backup.json`, next to it: put this copy in
place to go back. It is never written again; delete it for a newer one.

## Display size

`ui.scale` is in percent, from 80 to 130 in the settings; it is left out at 100. It
multiplies `--u`, the unit of all sizes (`frontend/src/scale.svelte.ts`). Grids and lists
count what fits from `pageWidth()` and `pageHeight()`. What fills the screen already has
the class `fits`: it gets smaller, never larger. While an application is in a corner, the
page keeps its usual size. The Twitch player and the browser take it when they open.
