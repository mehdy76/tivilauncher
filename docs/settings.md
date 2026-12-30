# Settings on the TV

Power menu > Settings: lists that open over one another, as on a phone. OK or right goes
down, Back or left goes up by one, on the line that was left. LB and RB go from group to
group, then from page to page.

```
[PC name, version, badge when an update waits]  -> About
Repair the settings (broken file) / Restart to apply (something waits for it)
Wi-Fi, Bluetooth, Ethernet, Phone remote
General       About (update, automatic updates), stats, language, on-screen keyboard,
              Startup (session on TiviLauncher, programs), reset, uninstall
Display       theme, display size, animations, highlight, transparency, evening
Home screen   Applications, layout, content of Discover
Screensaver   which one, delay, preview
Cast to the TV AirPlay, Miracast, forget the devices, see [cast](cast.md)
Assistant     engine, model, Groq and Claude keys, voice, speech recognition
Applications  YouTube, Twitch, Jellyfin, qBittorrent, Seerr, weather, news, browser,
              Photos (folders), Files (access from phones)
```

`settingsOf` in `frontend/src/screens/build.ts` lists every line; `settingsPc*.ts` has the
pages about programs, folders and keys, `cmd/tivilauncher/settings_windows.go` their half in Go.

## What the window of the PC does, and where it is on the TV

"Configurer TiviLauncher" (`tivilauncher-config`) stays as a way back when the TV cannot be
used. Nothing requires it. Both use `internal/preferences`.

| In the window | On the TV |
|---|---|
| Theme, layout, language | Display, Home screen, General |
| Applications: show, order, name, colour, program, options, add, remove | Home screen > Applications |
| On-screen keyboard | General |
| Photo folders, shares included | Photos |
| Google identifier and secret | YouTube |
| Twitch identifier, chat | Twitch |
| Jellyfin server | Jellyfin |
| qBittorrent: address, user, password, check | qBittorrent |
| Engine, keys, model, download | Assistant and voice |
| Session on the launcher, programs started with it | General > Startup |
| Broken file | Repair the settings, at the top |
| Reset, uninstall, version | General, and the card at the top |

- **At once**: applications, keys, model, and all that the TV had already. **After a restart**:
  photo folders, Google and Twitch identifiers. The TV asks once, and keeps a line at the top if
  the answer is "Later". **At the next logon**: the startup.
- **Two writers.** Each change reads `launcher.json` again under a lock (`launcher.json.lock`)
  and writes only what it changes. The window merges its lists with what the TV did meanwhile.
- **Secrets** are encrypted for the Windows account. The page never gets one back, phones never
  see the line where one is typed, and only its last sign shows.
- **Uninstalling** ends on the question of Windows (UAC), which a remote cannot answer: it takes
  a mouse or a keyboard. It is refused while an account still starts on the launcher.

Simulator: `?screen=settings&settings=page-home,apps,steam` opens these lines one after the
other, by their id. The other parameters are in `frontend/src/screens/settingsPc.dev.ts`.

Animations follow the “Animation effects” of Windows, which many TV PCs have turned off:
the line then says so. `Always` shows the transitions nonetheless, `Reduced` removes them.
The player and the menus of the browser follow Windows only.

## Checklist

- [ ] Each page tells its state, and the line at the bottom what is inside.
- [ ] Applications: add a program, move it, hide it, remove it: the home screen follows at once.
- [ ] A key pasted from a phone is accepted, and the assistant uses it without a restart.
- [ ] A folder of photos, a share typed by hand: the TV asks to restart, and shows them after.
- [ ] Startup: on, log off, log on; then off again. Reset and uninstall: on a spare PC only.
- [ ] Theme: the arrows change nothing, OK applies, and it is kept after a restart.
- [ ] Animations: with those of Windows off, `Always` brings the transitions back at once,
      and it is kept after a restart.
- [ ] Highlight: OK changes the frame and the halo of the line at once, and the menus of the
      player and of the browser when they next open.
- [ ] Voice: OK says a sentence with the chosen voice.
- [ ] Twitch account, OK, OK: still signed in. OK, Right, OK: signed out.
- [ ] Town, phone, server, news sources, stats: Back returns to the same line.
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
