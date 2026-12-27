# Phone

A phone on the same network can be a remote, a keyboard and a microphone, from a
page that the launcher serves. It can also show what the TV has: see Layouts. Nothing listens until somebody opens Menu >
Settings > Remote and keyboard > Phone as a remote; "Disconnect every phone", there, stops it again.

- **Pairing**: the QR code holds an address and a code, which works once, while its
  screen shows, and dies after 10 wrong tries. The phone then keeps a cookie.
- **Certificate**: browsers give the microphone to HTTPS only, so the PC makes its
  own certificate and the phone warns once. It lasts a year, or until the address
  of the PC changes: reserve that address in the router. An installed page is
  tied to it too.
- **Keyboard**: a line shown by the launcher is mirrored on the phone. Without one,
  the text is an order or a question. In another application it is typed as keys.
- **Microphone**: hold the button. The sound follows the path of the button of the
  remote, see [voice](voice.md), but no other microphone takes over.

## Layouts

The squares at the top of the remote choose one, and the first visit asks. The choice
stays on that phone.

| Layout | What it adds to the keys |
|---|---|
| Simple | Nothing |
| Tabs | A tab to watch, to request and to download, and what is on the TV |
| Drawer | The same, in a drawer pulled from the bottom, under small keys |
| Doors | The applications as on the home screen, above small keys, and Discover |

- **Watch**: Jellyfin, Twitch and YouTube, and a search in all of them. A tap opens a
  sheet, and its button starts the video on the TV. A channel can go beside another.
- **Twitch**: every live channel, the followed ones, the categories, and a search. The page
  of a channel has its videos and its clips, followed or not.
- **Request**: the lists of [Seerr](seerr.md), a search, the quality and the seasons.
- **Downloads**: [qBittorrent](qbittorrent.md), with pause, resume and try again.
- **Files**: those of the PC, once allowed on the TV, see [files](files.md).
- **PC**: the processor, memory and graphics card, then every network card and disk
  with two minutes of what goes through each, as in [stats](stats.md). A tab, a
  button at the foot of the drawer, or next to the applications of the doors. It
  is read only, and nothing is told of the programs.

**Every paired phone can do all this**, requests included, as whoever holds the remote
can. None can change a server, read a key, or delete a download; the files of the PC, which
they can rename and delete, must first be allowed on the TV. A module lists what phones may
call in `Phone`, in its `module.go`.

The phone asks the TV every 2.5 seconds while such a screen shows or a video is open, every
second under the sheet of a video, and every 5 seconds next to the keys. It loads the pictures
of Twitch, YouTube and TMDB by itself; those of Jellyfin come through the PC.

`tv.js` holds the state and the layouts, `screens.js` the screens. There is no build.

## The video of the PC

While a video is open on the TV, every layout, Simple too, shows a card with its title,
its progress and play or pause; in Tabs it takes the place of what the strip says. A tap
opens the sheet: the timeline (one order, when the finger leaves it), 10 and 30 seconds,
the previous and next video of the folder, sound, subtitles, speed, and the corner, the
full screen and closing. The phone is told the title and the tracks, never where the file
is. It opens one only from its list of files, with "Regarder sur la TV", and the PC checks
again that phones may see it (see [files](files.md) and [video](video.md)).

What was asked shows at once, and stays until the TV says the same, 4 seconds at most.

## The remote

The remote has no text. A picture above the ring tells what
went wrong; tapping it gives the words, which a screen reader reads by itself. Text
is left to pairing and to the steps of the installation.

The server is on port 8443, on one address of the PC: the one of the
default route of Windows, passing over a VPN, unless another one is chosen under the
QR code. The choice is the network card, so it outlives a new address; if the card
is gone, the default comes back. The setup opens it in Windows Firewall to the local subnet, on private networks only, and
uninstalling closes it. The launcher checks this when the screen of the QR code
opens and when another address is chosen: if no rule lets it in, it asks for an
administrator and adds the rule. That question needs a mouse or a keyboard. On a
network that Windows calls public, Windows asks instead, maybe behind the launcher.

There is one certificate for each address. They and the pairing are
encrypted in `phone-ADDRESS.cert` and `phone.token`, in `%LOCALAPPDATA%\TiviLauncher`.

Checked on an iPhone (Safari 27.3, 2026-12-26): the certificate, the
keys, the microphone, and WebSocket. **Not checked**: the layouts
other than Simple on a real phone, the page installed on the home screen, Android, and typing into YouTube or Jellyfin.
