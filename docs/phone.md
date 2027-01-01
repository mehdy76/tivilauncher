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

The last line of the controls chooses one, and the first visit asks. The choice
stays on that phone.

| Layout | What it adds to the keys |
|---|---|
| Simple | Nothing |
| Swipe | A touch pad in place of the ring, for the arrows and OK |
| Mouse | The same pad, as the mouse of the PC |
| Tabs | A tab to watch, to request and to download, and what is on the TV |
| Drawer | The same, in a drawer pulled from the bottom, under small keys |
| Doors | The applications as on the home screen, above small keys, and Discover |

The files of the PC are one tap away in every layout: the folder at the top of the
remote, and in Doors a folder next to Discover and Apps, for when their door is hidden
on the TV. Back at the first level returns where you came from. In Doors, Videos and
Photos open them too.

## The controls

The sliders at the top of the remote, and of every screen, lead to all that the TV can do;
in Tabs it is the last tab, in Doors the last sign. From there:

- **Now**: the sound, with a slider, and what plays: previous, play or pause, next. The radio
  only stops.
- **Turn off**: the sleep timer, the screen, the black screen, closing the apps, sleep, restart
  and shutdown. The last three ask first: the phone cannot wake the PC. The Windows desktop is
  not there, as the remote ends with it.
- **Radio, news, Internet, assistant**: the stations and favourites, the articles and their
  sources, a web address or a search with the favourite and last pages, a question or an order.
- **Bluetooth, Wi-Fi**: adding, joining and forgetting. What may cut the phone from the TV asks
  first. A password goes to Windows only, and is in no log.
- **TV settings**: every setting of the TV that has choices. The page of the TV tells Go what it
  shows (`ShownSettings`), so the words are the same, and a phone can only choose among them.
- **Home screen apps**: their order, and which ones show.

`control.js` holds these pages and what they do, `phonecontrol_windows.go` carries it out. While
one shows, the phone asks for it (`do/look`) as often as for the rest, except the news: once a minute.

What stays on the TV: accounts (but for the Tesla), keys, servers and the installation, which "Open the settings
on the TV" leads to; the weather, the photos and the schedule of the channels open from the phone and are read there.

## Themes

The page has every theme of the TV, under the same names, in all layouts. It follows the TV,
the evening theme included: the page of the TV tells Go which one it shows (`ShownTheme`),
and a paired phone gets the name with the rest (`theme` in `/tv`). Nothing is told before
pairing. The same line of the controls also chooses another theme for that phone only.
The last theme is kept on the phone, and `theme.js` applies it before the first paint.

`phone.css` holds one block of variables for each theme, and no colour outside them but
those of the content. `look.js` chooses the block and colours the bars of the browser.
Fonts are those of the phone: nothing is loaded. To add a theme to the TV, add its block,
its name in `look.js` and in both languages of `words.js`: `phone.test.ts` checks it, and
the contrasts.

## The two touch pads

`touch.js` turns fingers into orders, `pad.js` sends them.

- **Swipe**: a slide gives arrows, one per step, each in its own direction. A faster
  slide takes shorter steps, 11 a second at most, and what comes faster is dropped. A tap
  is OK, a finger held still half a second is the long OK. They are the same keys as the ring.
- **Mouse**: a slide moves the pointer, further for a faster finger. A tap clicks, two
  taps click twice. Two fingers tap for the right button, and slide for the wheel, the page
  following the fingers. To drag, tap then slide, or hold still then slide.

The mouse goes through a WebSocket (`/mouse`), 50 moves a second at most, merged while
the network is slow and never kept while it is lost. It is for paired phones, from the
page of the PC. A held button is released when the phone lifts, leaves, changes layout
or says nothing for 2 seconds. Movements are not logged. Windows takes them as those of
a mouse, so they wake the screen; a window run as administrator ignores them.

A screen reader cannot slide: activating the pad is OK, or a click, and the layout
button stays.

- **Watch**: Jellyfin, Twitch and YouTube, and a search in all of them; all of YouTube when
  asked, as it allows few searches a day. A tap opens a
  sheet, and its button starts the video on the TV. A channel can go beside another.
- **Twitch**: every live channel, the followed ones, the categories, and a search. The page
  of a channel has its videos and its clips, followed or not, and writes in its chat.
- **Request**: the lists of [Seerr](seerr.md), a search, the quality and the seasons.
- **Downloads**: [qBittorrent](qbittorrent.md), with pause, resume and try again.
- **Games**: the phone is the pad of the [games](games.md) of the TV.
- **Car**: the battery of the [Tesla](tesla.md), its climate and heated seats, and its setup.
- **Files**: those of the PC, once allowed on the TV, see [files](files.md).
- **PC**: the processor, memory and graphics card, then every network card and disk
  with two minutes of what goes through each, as in [stats](stats.md). It is in the controls. It
  is read only, and nothing is told of the programs.

**Every paired phone can do all this**, the mouse and requests included, as whoever holds the remote
can. None can change a server, read a key, or delete a download, but for the Tesla, which they can
connect and forget, without ever reading its codes; the files of the PC, which
they can rename and delete, must first be allowed on the TV. Every phone paired can turn the PC off and change its network: pair only those you trust. A module lists what phones may
call in `Phone`, in its `module.go`.

The phone asks the TV every 2.5 seconds while such a screen shows or a video is open, every
second under the sheet of a video, and every 5 seconds next to the keys. It loads the pictures
of Twitch, YouTube and TMDB by itself; those of Jellyfin come through the PC.

`tv.js` holds the state and the layouts, `screens.js` the screens. There is no build.

## What is open

In every layout, a line by the thumb names what is on the TV, and a tap lists all that is open:
large, in a corner, away or closed. When several streams share the player of Twitch, each has
its own line there, with its picture: in full screen, or closed alone. A small TV places what is in a corner, and the last change can be undone. "Tous à l'écran" shows
them together again. A video of the PC takes the place of that line: its sheet leads to the list.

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

To check with a real phone and the TV, for the touch pads and the files:

- [ ] Slides feel right: the length of a step, the speed, no arrow after the finger stops.
- [ ] The pointer: its speed, small targets, both screens if there are two.
- [ ] Tap, double tap, two-finger tap, wheel up and down, and across.
- [ ] Drag of a window both ways, and the button is let go when the phone is locked
      or the Wi-Fi is cut while dragging.
- [ ] The controls: the volume follows the finger, joining a Wi-Fi network, adding a Bluetooth device, sleep.
- [ ] A move wakes the screen saver, and the pointer shows on the launcher.
- [ ] No scroll, zoom, selection or swipe back under the finger (Safari and Chrome).
- [ ] The vibration (Android; an iPhone has none for pages).
- [ ] VoiceOver or TalkBack: the pad is named, and another layout can be chosen.
