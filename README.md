# TiviLauncher

<p align="center">
  <img src="docs/screenshots/discover.webp" width="100%" alt="The Discover tab: a series to resume, and the rows below it">
</p>

Turns a Windows 11 PC into a TV box driven by a Xiaomi `2717:32B2` Bluetooth
remote. Current stage: **batch 6**. Nine installed programs. Keys are the only contract
between the first two (Home is F24, Power is F23, the microphone is F21):

- `tivilauncher-bridge`, elevated, turns the remote's buttons into keystrokes;
- `tivilauncher`, not elevated, is the home screen that opens YouTube and Jellyfin, and
  browses Twitch, tells the weather and answers questions;
- `tivilauncher-twitch`, started by the home screen, plays up to four Twitch channels,
  or one video or clip;
- `tivilauncher-browser`, started by the home screen, shows web sites with the remote;
- `tivilauncher-video`, started by the home screen, plays the videos of the PC;
- `tivilauncher-miracast`, started by the home screen, receives the screen of a phone or
  of a PC, see [cast](docs/cast.md);
- `tivilauncher-shell`, not elevated, runs the home screen instead of the desktop;
- `tivilauncher-update`, elevated, installs signed updates, see
  [updates](docs/updates.md);
- `tivilauncher-config`, not elevated, is the settings window for the PC.

`tivilauncher-setup.exe` holds them all and installs them.

To install a released version, download `tivilauncher-setup.exe` from the
[last release](https://github.com/mehdy76/tivilauncher/releases/latest) and open
it. Windows may show a warning, because the file has no paid certificate: "More
info", then "Run anyway". Then "Configurer TiviLauncher", in the Start menu,
changes the settings.

Checklists: [batch 0](docs/batch-0.md), [batch 1](docs/batch-1.md),
[batch 2](docs/batch-2.md), [batch 3](docs/batch-3.md),
[batch 4](docs/batch-4.md), [batch 5](docs/batch-5.md), [batch 6](docs/batch-6.md).

Three tiles look through the PC the same way: [Files](docs/files.md), Videos, which shows
the videos alone, and [Photos](docs/photos.md).

## Screenshots

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/apps.webp" width="100%" alt="The applications, in columns"><br>The applications, in columns</td>
    <td width="50%"><img src="docs/screenshots/mosaic.webp" width="100%" alt="Discover as a mosaic, in the synthwave theme"><br>Discover as a mosaic, in the synthwave theme</td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/screenshots/player.webp" width="100%" alt="Several Twitch streams at once"><br>Several Twitch streams at once</td>
    <td width="50%"><img src="docs/screenshots/switcher.webp" width="100%" alt="The applications that are open"><br>The applications that are open</td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/screenshots/twitch.webp" width="100%" alt="The followed channels that are live"><br>The followed channels that are live</td>
    <td width="50%"><img src="docs/screenshots/seerr.webp" width="100%" alt="Films and series to request, with Seerr"><br>Films and series to request, with Seerr</td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/screenshots/assistant.webp" width="100%" alt="The assistant looks for something to watch"><br>The assistant looks for something to watch</td>
    <td width="50%"><img src="docs/screenshots/weather.webp" width="100%" alt="The weather, hour by hour"><br>The weather, hour by hour</td>
  </tr>
</table>

A phone as a remote, and to choose what to watch:

<p align="center">
  <img src="docs/screenshots/phone-remote.webp" width="280" alt="The remote on a phone">
  <img src="docs/screenshots/phone-watch.webp" width="280" alt="What to watch, on a phone">
</p>

The films, channels and pictures are invented. The interface is in French here, and also
exists in English, see [languages, themes and layouts](#languages-themes-and-layouts).

## Build and test

```powershell
.\build.ps1
go vet ./...
go test ./...
npm --prefix frontend run check
npm --prefix frontend test
```

Build first: the launcher embeds `frontend/dist`. A name ending
in `w` in `bin` is the same program without a console, for Windows to start. `-race` needs a C compiler: only
CI runs it, with `golangci-lint`, see `.github/workflows/ci.yml`.

`npm --prefix frontend run dev` shows the interface in a browser with a
simulated backend; `frontend/src/dev.ts` lists the states it can show, and
`frontend/src/desktop/dev.ts` those of `/config.html` and `/setup.html`.

## Launcher

Run `.\bin\tivilauncher.exe`; Alt+F4 quits it, and closes the applications it
started. Its settings are changed with `tivilauncher-config` on the PC, or partly on
the TV in Power menu > Settings. Both write
`%APPDATA%\TiviLauncher\launcher.json`, which nobody has to edit by hand:

```json
{
  "version": 1,
  "ui": { "language": "fr", "theme": "velvet", "layout": "columns", "keyboard": "azerty" },
  "apps": [
    {
      "id": "youtube",
      "name": "YouTube",
      "exe": "%LOCALAPPDATA%\\Programs\\VacuumTube\\VacuumTube.exe",
      "args": ["--fullscreen"],
      "source": "youtube",
      "icon": "youtube",
      "hue": 25
    },
    { "id": "twitch", "name": "Twitch", "view": "twitch", "icon": "twitch", "hue": 325 }
  ],
  "twitch": { "clientId": "", "chat": false, "language": "fr" },
  "jellyfin": { "url": "https://tv.example.com" },
  "startup": [
    { "exe": "%ProgramFiles%\\Docker\\Docker\\Docker Desktop.exe" }
  ]
}
```

After 5 minutes without a press, the TV shows a screensaver, to spare an OLED
screen: see [screensaver](docs/screensaver.md). The Power menu has a sleep timer, a
black screen for music, a button that closes the applications before the TV is turned off, and
an optional evening mode darkens TiviLauncher at night: see [evening](docs/evening.md).

Missing `ui` fields keep their default; `apps` replaces the default list. An
invalid file is reported on the home screen and the defaults are used. A `hidden`
application keeps its settings but does not show. `hue`
(0-359) is the only colour an application has: themes derive the rest from it.
`startup` is empty by default and only used without the desktop, see below. Logs
are in `%LOCALAPPDATA%\TiviLauncher\logs`.

An application has either an `exe` or a `view`, a screen of the launcher itself.
They are `twitch`, `weather`, `qbittorrent`, `seerr`, `files`, `videos`, `photos`, `tesla`, `games`, `assistant`,
`news`, `radio` and `browser`. One with a `url` is a site
pinned from the browser. `"source": "jellyfin"` marks the application that plays what the
Jellyfin rows offer, and `"source": "youtube"` the same for YouTube: it has to be
VacuumTube, for its `--deeplink` option. Steam is found by its `steam.exe`: see
[steam](docs/steam.md).

Neither touches an invalid file; `tivilauncher-config` offers to put it aside.
When the file changes, the launcher starts again as soon as the home screen is in
front with no application open.

### Twitch

Releases have an application identifier built in: nothing to do but scan the code.
It comes from the `TIVILAUNCHER_TWITCH_CLIENT_ID` GitHub secret, or environment
variable for a local build. It is an identifier, not a password: it stays out of
the source code, but anyone can read it in the program.

Without it, Twitch wants the program to be registered, once:

1. On <https://dev.twitch.tv/console/apps>, register an application: any name,
   OAuth redirect URL `http://localhost:3000` (unused), client type **Public**.
   Twitch asks for two-factor authentication on the account first.
2. Copy its Client ID to the GitHub secret, or to `tivilauncher-config`. A
   Public application has no client secret: never put one here.
3. Restart the launcher, open Twitch and scan the code with a phone.

TiviLauncher asks to read the followed channels (`user:read:follows`) and to write
in the chat (`user:write:chat`). A session older than the chat keeps working
without it, until the next sign-in. Twitch lets no program follow a channel: that
is done on its site. The channels to discover are in `twitch.language`, or in
every language with `all`. The
session is in `%LOCALAPPDATA%\TiviLauncher\twitch.token`, which only the same Windows
account can decrypt. Signing out is in the settings screen.

OK on a live channel plays it at once. Holding OK opens its page: videos, clips,
chat, and "Ajouter à côté" while the player is open.

In the player, OK or Down shows the buttons, Up the followed channels that are live
(then Down, all the channels), Left goes to the next stream (or the list, with one),
Right shows the chat and Back closes. "Add a stream" goes to the Twitch screens, while
what plays goes on in the corner: OK there puts a channel beside, Back returns to the
player. Up to four streams show as small pictures in a corner, a column or a mosaic;
only the main one is heard. The chat goes over the video, where its position, size,
text and background can be set, or next to it. It is only read there: writing is on
the page of the channel.

The player is the official one, not signed in: it shows advertising, which is never
blocked or skipped. When Twitch asks to confirm that you want to see content for
certain audiences, the player accepts for you. The sound of the advertisements is
normal, low or off. When you change channel, the present one stays until the
advertisement of the new one is over. Twitch asks that embedded players be at least
400 x 300 and not obscured: a chat or a small picture over a video is your choice, at
your own judgement.

See [docs/twitch.md](docs/twitch.md) for the details, the development options and a
checklist.

### Jellyfin

Set the server address, then press Down on Jellyfin: the screen gives a code to enter
in Jellyfin under your profile > Quick Connect, from any device already signed
in. `https` is required outside the local network. The session is encrypted in
`%LOCALAPPDATA%\TiviLauncher\jellyfin.token`.

The rows start a title in Jellyfin Media Player, which has its own sign-in, by
asking the server to play it on this PC. The server knows the PC by its name; if
Jellyfin's dashboard shows another one, set it in `jellyfin.device`.

### YouTube

The home screen shows the latest videos of the subscriptions, once Google knows the
program. On <https://console.cloud.google.com>:

1. Create a project, and enable **YouTube Data API v3** in it.
2. Fill in the OAuth consent screen, for external users, then **publish** the
   application. While it is only "Testing", Google ends the session every 7 days.
3. Create an OAuth client of type **TVs and Limited Input devices**, and paste its
   client ID and secret in `tivilauncher-config`. They are encrypted in
   `%LOCALAPPDATA%\TiviLauncher\youtube.client`.
4. Press Down on YouTube and scan the code. Google may warn that the application is
   not verified: it is yours.

A build with `TIVILAUNCHER_GOOGLE_CLIENT_ID` and `TIVILAUNCHER_GOOGLE_CLIENT_SECRET`,
as environment variables or GitHub secrets, has them built in: only step 4 is left.
Anyone can read them in the program, and its users share the daily requests.

The screen also lists the channels: OK on one shows its latest videos.

TiviLauncher only asks to read the account (`youtube.readonly`). The session is
encrypted in `%LOCALAPPDATA%\TiviLauncher\youtube.token`. The API gives neither the
recommendations nor the history: the suggestions are ranked [on the PC](docs/home.md). It does not tell Shorts apart either: videos of 3
minutes or less are left out. Google allows 10,000 requests a day and each channel
takes one, so the rows refresh every 15 minutes with few subscriptions, and less
often with many. At most 500 channels are followed.

VacuumTube has its own sign-in, and may ask which account to use before it plays.

### Videos of the PC

OK on a video, in Videos or in [Files](docs/files.md), plays it: full screen, in the corner or behind, with
its sound tracks, its subtitles and those in files next to it. It starts again where it was
stopped. [mpv](https://mpv.io) reads the files. It is not in the installer: the first video
asks before it downloads it (29 MB). See [docs/video.md](docs/video.md).

### Several applications at once

Holding Home lists the applications that are open: go to one, put it in a corner
or close it. A short press shows the home screen over the video, and a second press pauses it.
See [docs/multitask.md](docs/multitask.md).

### Discover

The home screen has two tabs, reached with Up: Discover, one page with what to watch now
from every service, and Apps. Settings > Home and applications chooses its rows. See
[docs/home.md](docs/home.md).

### Arranging the home screen

Holding OK on an application offers to move or hide it. While it moves, Left and
Right carry it, OK places it and Back puts it back. A hidden application comes back
from Power menu > Settings. With a mouse, the right button does the same as holding OK.

### Keyboard, mouse and controller

`ui.keyboard` is the arrangement of the letters on the TV: `azerty` by default,
`qwerty` or `abc`. A real keyboard types directly, and a mouse points at what the
remote would focus on.

Each press on the remote, or on a phone used as one, makes a farting noise, picked at
random among the [recordings](internal/fart/sounds/README.md) of
`internal/fart`. A button that is held makes it once, or twice on a phone.
Settings > "General" makes it louder, quieter or silent.

A gibbon also calls at random moments, every 8 to 25 minutes, over any application.
`internal/gibbon` computes its song, never twice the same. It keeps quiet when the screen
is off or the home screen unused. Settings > "General" makes it rarer, more frequent or silent.

Gnarf, a monster, can jump at the whole screen with a loud shriek, over any application.
It never does until Settings > "General" > "Jump scares" asks for it: every 45 minutes to
2 hours, or every 5 to 20 minutes. `internal/scream` computes its face and its voice. The
picture shakes without any flash.

The hints on the screen name the buttons of what was used last: the remote, a
controller, a keyboard or the mouse. Plugging something in changes nothing.

Four letters are enough to go around, whatever the keyboard is. On the pages of the
launcher and over its own players, press them. In another application, where they may be
part of a word, hold them for half a second. "Keyboard and mouse shortcuts", in Settings >
General, turns them off.

| Keyboard | Mouse | Does |
| --- | --- | --- |
| H | Click with the wheel | Home |
| A | The same, held | The open applications ("applis") |
| M | | The menu |
| V | | The microphone ("voix", voice) |
| Esc | Side button, the one that goes back | Back |

While a line is being typed, they are letters. So are they with Shift, Ctrl, Alt or
Windows, and in Windows itself or any program that the launcher did not open. Steam and its
games keep every letter and button: there, the Home key does what H does. The browser keeps
the side button. The pointer hides after 3 seconds without a move, over the applications
too, and comes back as soon as it moves.

| Xbox controller | Does |
| --- | --- |
| Left stick or cross, A, B | Arrows, OK, Back; A held is OK held |
| X, Y | Erases while typing; the microphone |
| LB, RB | The tab, the list or the day before and after; while typing, capitals and space |
| LT, RT | Goes several places at once; while typing, the first letter and the last key |
| Right stick | Scrolls |
| Menu | The power menu |
| View | The open applications |
| View and Menu | Home, from any application; held for half a second, Home held |
| View and Up or Down | The volume |

The Twitch player, the videos and the browser have their own: see [twitch](docs/twitch.md),
[video](docs/video.md) and [browser](docs/browser.md). YouTube and Jellyfin read the controller by themselves, so
the launcher only keeps View and Menu there: nothing acts twice. Windows keeps the
Xbox button. A remote that Windows takes for a keyboard gets the hints of a keyboard.

### Microphone

The microphone of the remote, or else that of the PC, fills the line being typed,
and otherwise takes orders: open an application, change the volume, look for
something on Twitch. Anything else is a question for the assistant. It never turns
the PC off. Speech is recognised on the PC, nothing is sent. It has to be
installed, see [voice](docs/voice.md).

"Fais un bruit de vache", "imite un chien enroué" or "make a laser sound" makes that noise,
over any application, with an animated picture that follows it. "Refais le bruit" plays it
again, OK or Back stops it. It needs the key of Groq, which writes how the noise sounds:
`internal/noise` plays it, and nothing is recorded. Each noise takes one request. The
pictures are the [animated emojis](https://googlefonts.github.io/noto-emoji-animation/) of
Google (CC BY 4.0), downloaded when needed: only the name of the emoji is sent.

### Phone

A phone can be a remote, a keyboard and a microphone: scan the code of Menu >
Phone. It can also start a video, request a title and follow the downloads, in the
layout that each phone chooses. See [phone](docs/phone.md).

### Stats for nerds

Menu > Settings > System > Stats for nerds shows the processor, memory, graphics card,
every network card and disk, and the programs of the PC, and can end a program of
yours. It costs nothing when closed, see [stats](docs/stats.md).

### Network and Bluetooth

Menu > Settings > Network and Bluetooth turns the Wi-Fi and the Bluetooth on or off,
connects to a network, pairs a remote or a controller, and tells whether the cable is
plugged in. See [settings](docs/settings.md#network-and-bluetooth).

### Weather and assistant

The weather comes from [Open-Meteo](https://open-meteo.com), without an account,
for the city chosen on the TV: rain, wind, UV, air quality and pollens, hour by hour
for a week (4 or 5 days for the air). The assistant uses either
[Ollama](https://ollama.com), on the PC, or [Groq](https://console.groq.com), which is
free up to a number of requests a day, or the Claude API, which costs money. The last
two are sent the questions. Their keys are typed in `tivilauncher-config` and kept
encrypted in `%LOCALAPPDATA%\TiviLauncher`, in `groq.key` and `claude.key`.

Something to watch takes Groq 2 or 3 requests: one to search, one to start it. The
limits of an account are on <https://console.groq.com/settings/limits>. When they are
reached, or without the Internet, the model of Ollama answers instead if it is there,
and the screen says so. A wrong key is reported, not hidden that way.

The assistant can also search Jellyfin, YouTube and Twitch, start what it finds, and
open an application: "mets le dernier Squeezie". When several results may suit, it
shows them to choose from. It also knows what was last played, the results of the
previous request, what is left to finish, what is new and who is live: "mets la
suite", "plutôt le deuxième", "reprends ma série". It forgets the first two when the
launcher stops. It reads the headlines and the forecast of any town, and
opens the web browser when asked. It cannot turn the PC off or change a setting, and
after reading headlines it starts nothing in the same answer: strangers wrote them.
With Groq or Claude, what was last played and the titles found are sent along with the
question. Google
allows 100 YouTube searches a day, so the subscriptions are looked at first.

The model is chosen in Settings > Voice and assistant on the TV, among those that are downloaded, or in
`tivilauncher-config`, which can also download one. It matters: of the 50 phrases below,
`qwen3.5:4b` got 45 right and the default `ministral-3:3b` 31, in 1 to 2 s with a
graphics card. Without one (4 cores of a Ryzen 7 3800X), the first takes 30 s and the
second about 5 s: choose `qwen3.5:4b` on a PC with a graphics card, not on a mini PC. The
advised ones are listed in `internal/assistant/models.go`. To compare models on this PC:

```powershell
go test ./internal/assistant -run TestLive -v -live qwen3.5:4b,ministral-3:3b
```

The phrases are in `internal/assistant/live_test.go`, with a made up library. A
model named `claude-…` is asked with the key of `ANTHROPIC_API_KEY`, which costs money, and `groq:openai/gpt-oss-120b` with that of
`GROQ_API_KEY`: the 50 phrases may take more than the requests of a day.

It can read its answers aloud, in French, with a choice of voices that run on this PC:
see [voices](docs/speech.md).

### News

Headlines from RSS and Atom feeds, without an account. The sources are chosen on the
TV, in a list by topic or by typing the address of a site or of a feed: see
[news](docs/news.md).

### Radio

Internet radio with French stations, which goes on behind the screens of the launcher
and stops when a video starts. See [radio](docs/radio.md).

### qBittorrent

What a qBittorrent server downloads, with its progress, and a way to pause it. Set up in
`tivilauncher-config` or on the TV. See [qBittorrent](docs/qbittorrent.md).

### Seerr

Films and series to look through, search and request on a Seerr server, with suggestions in
Discover. Set up on the TV. See [Seerr](docs/seerr.md).

### Games

Five small games: a snake, a pong, a brick breaker, falling blocks and 2048. They are played with
the remote, a keyboard, a controller, or a phone: the gamepad at the top of its remote makes it a
pad. Up to four phones play together. See [Games](docs/games.md).

### Tesla

The battery of the car, at the top of the home screen too, its climate and its heated seats,
on the TV and on the phone. It cannot unlock the car. See [Tesla](docs/tesla.md).

### Files

The drives and folders of the PC, with favourites, renaming and deleting. Once allowed on
the TV, a paired phone does the same, downloads files and sends some. See [files](docs/files.md).

### Browser

Any site, with the arrows, OK and Back: the focus goes from link to link, or a pointer
moves. Holding OK opens the menu: favourites, pin to the home screen, zoom, reader,
advertisements. These and the trackers are blocked by default, everywhere or not in
Settings > News and browser, or for one site in the menu. Searches go to DuckDuckGo
unless another engine is chosen. See [browser](docs/browser.md).

### Languages, themes and layouts

They are independent, and an unknown name falls back to the default.

| Setting | Values | To add one |
|---|---|---|
| `language` | `fr`, `en` | Copy `src/i18n/en.ts`, list it in `src/i18n/index.ts`. A missing text is a type error |
| `theme` | `velvet`, `graphite`, `glass`, `oled`, `cinema`, `nordic`, `synthwave`, `miami`, `gothic`, `console`, `daylight` (light), `contrast` | Copy `src/themes/velvet.css`, list it in `src/themes/index.ts` |
| `layout` | `columns`, `shelf`, `mosaic`, `summary` | Create a folder in `src/layouts`, list it in `src/layouts/index.ts` |

A layout is a whole interface. It draws a `HomeView` (`src/types.ts`) and says
where the arrows lead; it holds no state, text or launching code. With a `discover`
of its own, it also arranges the Discover tab; without one, that tab is a page of rows.

### Settings of the TV

An option is one line of `settingsOf` (`src/screens/build.ts`), which says its menu, its
group and its values. Its name goes in `settings` of `src/i18n`, what it does in `help`
of `src/screens/settings.fr.ts` and `settings.en.ts`: a missing text is a type error.
`"false"` and `"true"` make a switch. To show its values as pictures, add it to
`pictureColumns` (`src/screens/settings.ts`) and its drawing to `previews`
(`SettingsMenu.svelte`). See [settings](docs/settings.md).

### Rules to keep

- The `Launcher` service is callable from its page. Never bind it to a window
  that shows third-party content.
- `tivilauncher-twitch` shows a third-party page: it has no service, and its Wails
  channel to Go is cut. Its page comes from a server on 127.0.0.1, because
  Twitch only plays inside a named host.
- `tivilauncher-browser` shows any page, so it trusts none. It has no service and no
  Wails channel, a page cannot reach a program of this PC, and it only leaves orders
  such as "pin this" in a file, which the launcher checks. Its menus are another window,
  never put in the page. A wrong certificate is never bypassed.
- Nothing may cover the Twitch player while it loads, not even a text: Twitch
  would not start.
- Each Twitch stream has its own window: Twitch pauses a player that anything of its
  own page covers. The menus and the chat are a transparent window above. Moving a
  stream does not restart it.
- A live stream whose duration is still 0 is showing an advertisement. This is not
  documented by Twitch, and advertisements in the middle of a stream are not detected.
- With an advertisement first, Twitch often waits for a click on its play button and
  ignores `play()`. The page then asks its program for a click in the middle of the
  video, three times at most. The advertisement plays as usual.
- `internal/source` holds what services with a sign-in have in common. A new one
  only needs a `Provider`.
- The weather and qBittorrent are modules: the rest of the launcher knows them only through
  `internal/module` and `frontend/src/modules/module.ts`. The two lists of modules are in
  `internal/modules` and `frontend/src/modules/index.ts`. See
  [the architecture](docs/architecture.md), in French.
- The launcher asks the page for a sign of life every 5 s. Without it, the launcher reloads the page
  after 30 s in front, and exits after 60 s for the supervisor to start it again.
- An application that nobody sees is paused, if Windows knows that it is playing.
  One that does not register with the Windows media controls keeps playing, silent.

## Install

`tivilauncher-setup.exe`, which `build.ps1` also builds, does all of this from a
window, for the current account. If the user agrees, it installs the
[driver of the remote](#reading-the-remote) or turns the Bluetooth setting on. It also offers
a shortcut on the desktop and these programs, downloaded from their authors:
[VacuumTube](https://github.com/shy1132/VacuumTube) for YouTube, Jellyfin Media
Player, the [speech recognition](docs/voice.md), the
[voices of the assistant](docs/speech.md), and Ollama with the model of the assistant. `internal/extras` holds the address and the SHA-256 of each installer, to
change together; Ollama checks its models itself. Uninstalling TiviLauncher removes
the shortcut and leaves these programs.

The driver is the one of
[xiaomi-remote-filter](https://github.com/mehdy76/xiaomi-remote-filter), which
`build.ps1` downloads from its release and packs in the setup. The version, the size
and the SHA-256 are in `internal/extras/filter.go`: change them together, after a test
with the remote. Updates of TiviLauncher leave the driver alone: only the setup
installs a new one. Uninstalling removes it only if the setup had installed it.

The rest of this section is the same by hand. From an elevated PowerShell in this
directory:

```powershell
.\bin\tivilauncher-bridge.exe install
```

If TvShell, the former name, is installed, remove it first, elevated:
`.\bin\tvshell-bridge.exe uninstall`. Settings and sign-ins move by themselves
when TiviLauncher starts.

This copies all programs to `C:\Program Files\TiviLauncher` and registers the
`TiviLauncherBridge` task, which runs elevated at logon, and `TiviLauncherUpdate`,
which only runs when the launcher asks. Run it again to upgrade,
with `--user` if a TV account exists;
the configuration is kept. It also adds the Start menu entries and the one in
Windows Settings > Installed apps, which uninstalls. `uninstall` reverts it and `status` describes it.

An elevated bridge is needed for the remote to work over elevated windows. The
task cannot elevate an account that is not an administrator.

### Start on the TV instead of the desktop

This applies to one account, which should be used for nothing else. It must be an
administrator, or the bridge cannot be elevated, and another administrator must
exist to repair the PC from a normal desktop.

1. Create the account, here `TV`. From the other one, elevated:
   `.\bin\tivilauncher-bridge.exe install --user TV`. The remote then only works in
   the TV account, as there is one task.
2. Log on as `TV`. Install and sign in to the applications there: they belong to
   each account. Check that `C:\Program Files\TiviLauncher\tivilauncher.exe` works.
3. Still as `TV`, in "Configurer TiviLauncher" > "Démarrage", or in a PowerShell
   that is not elevated:
   `& 'C:\Program Files\TiviLauncher\tivilauncher-shell.exe' install`. Log off and on.
4. For a PC that starts without a password, set up Autologon (Sysinternals)
   yourself, and in Settings > Accounts > Sign-in options, never ask to sign in
   after sleep. TiviLauncher handles no password.

`tivilauncher-shell` also has `status` and `uninstall`, which gives the desktop back.
Run it in the TV account before removing the programs with
`tivilauncher-bridge uninstall`, which refuses otherwise.

Without the desktop, Windows starts neither the `Run` registry keys nor the
Startup folder. List what must still run, Docker Desktop for example, in
`startup`; it starts minimised. Scheduled tasks and services are not affected.

If the launcher stops 3 times within a minute, the desktop comes back until the
next logon. If the screen stays empty: Ctrl+Shift+Esc, Run new task,
the `uninstall` command above, then log off and on. `explorer.exe` alone would only
open a folder.

## Reading the remote

Windows garbles or drops the buttons of this remote. The bridge reads them in one of
two ways, looks every 5 s for which one applies, and `status` shows it:

| Driver serves the remote | Bluetooth trace set | The bridge reads |
|---|---|---|
| yes | either | the driver, through Raw Input |
| no | yes | the Bluetooth trace, and intercepts the wrong keys of Windows |
| no | no | nothing: `bridge.log` says to install the driver again, or to turn the trace on |

Without a paired remote and without the trace, the bridge waits for one if the driver
is installed. Pairing again or a major update of Windows may put the driver of Windows
back.

The trace goes off by itself, with effect at the next start of Windows, after the first
button read through the driver, but only if the setup had turned it on or the user
agreed there. From then on nothing replaces the driver at once: `tracing on` and a
restart bring the trace back. The bridge never turns it on by itself.

## Security

The driver has no paid certificate. Its script creates one on the PC, which the whole
PC trusts as a root authority, signs the driver, and destroys the private key at once.
The driver runs in user mode. Any program can then read the buttons of the remote, and
listen to its [microphone](docs/voice.md) while its button is held. The version in the
setup is a beta, for this microphone.

The trace (`tracing on`, then a restart) keeps the content of HID reports. While it is
on, elevated programs and members of *Performance Log Users* can read all Bluetooth
traffic, including what is typed on a Bluetooth keyboard and pairing keys. Undo it with
`tracing off` and a restart. It also makes the bridge hold back the right arrow of a
real keyboard for up to 0.3 s, so a key typed right after it can overtake it. Shortcuts
such as Ctrl+Right are not delayed. None of this applies with the driver.

The bridge never logs keystrokes or unrecognised payloads.

Updates run elevated. A release must be signed with the key in the GitHub
secrets, so whoever takes over the GitHub account can run programs on the TV:
protect it with two-factor authentication.

## Bridge configuration

`C:\Program Files\TiviLauncher\bridge.json`, writable by administrators only and
read at startup. Missing fields keep their default; unknown fields, buttons or
keys and out-of-range values stop the bridge with an explicit error in
`logs\bridge.log`. To apply a change, run `stop` then `start`, elevated. Avoid
`schtasks /End`: it leaves the Bluetooth trace recording with nobody reading it.

Keys: `none`, `enter`, `escape`, `backspace`, `space`, `left`, `up`, `right`,
`down`, `apps`, `f22`, `f23`, `f24`, `browser-back`, `volume-up`,
`volume-down`, `media-play-pause`.

If nothing responds after pairing the remote again without the driver, run `stop`, then
`tivilauncher-bridge --diagnose --any-handle` to read the new `handle`.
