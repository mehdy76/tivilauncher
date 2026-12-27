# Videos of the PC

`tivilauncher-video` plays a file of the PC full screen, in the corner or behind, like a
stream of Twitch. [mpv](https://mpv.io) reads the file; the menus are ours.

## Using it

OK on a video, in Videos or in [Files](files.md), or "Regarder sur la TV" on a [phone](phone.md).

**Videos** is a tile of its own: the explorer of [Files](files.md) with the folders and the videos
alone. It starts with Vidéos, Téléchargements and Bureau, then the drives, and has the same
favourites. A folder with other files only says how many are in Files.

| Key | Over the video |
| --- | --- |
| OK | Pause, with the bar |
| Left, right | 10 seconds; held, faster and faster |
| Down | The buttons: previous and next, sound, subtitles, options, back to the start |
| Up | Back to the start, while the message says where the video was resumed |
| Back | The corner, and the list of files again |

On a controller, also: LB and RB, the chapter before and after, or the panel next to it; LT and
RT, 2 minutes; X, pause; Menu, the buttons.

- **Resuming**: the last 300 videos are remembered in `video-resume.json`, by a fingerprint of
  their path and not their name. Neither the first minute nor the last 5 % are.
- **Choices**: the languages, the size of the subtitles, the picture and "next video" stay for the
  other videos, in `video-player.json`. The delays are of one video.
- **Next video**: the one after it in the folder, in the order of their numbers, 8 seconds after
  the end.
- **mpv**: downloaded once from its official release, checked against the SHA-256 in
  `internal/extras/engine.go`, and kept in `%LOCALAPPDATA%\TiviLauncher\mpv`. It is under
  the GPL, and is therefore not in the installer. The settings of an mpv that the user has are
  not read.
- A file that is not what its name says, like a playlist named `.mkv`, cannot make mpv use the
  network.

## Who does what

| Part | Where |
| --- | --- |
| Orders, what plays, titles, where the user stopped | `internal/video` |
| mpv: its process, and JSON over a named pipe | `internal/mpv` |
| The windows and the server of the page | `cmd/tivilauncher-video` |
| The names of the buttons in the hints, shared with Twitch | `internal/hints` |
| The menus over the video | `frontend/src/video`, `frontend/video.html` |
| Opening, the open applications, mpv downloaded the first time | `cmd/tivilauncher/video_windows.go` |
| The controls on the phone | `internal/phone/page/video.js` |

```
launcher --(starts it again: video.Order.Args)--> player --(named pipe)--> mpv.exe
launcher <--(video-playing.json, then an event)-- player
```

Windows, from the bottom: the host (black, has the keyboard, the only one the launcher
sees), the picture (a plain window that mpv is given with `--wid`), the page (transparent).

## Page and program

The page is served on localhost with a token, as for Twitch. Every path is a POST with `X-Token`.

| Path | Body | Answer |
| --- | --- | --- |
| `/state` | | `{ view: View, settings: Settings }` |
| `/next?after=N` | | the next `View` whose `serial` is above N, or 204 after 25 s |
| `/do` | `video.Order` | 204 |
| `/settings` | `Settings` | 204: saved, and applied to mpv at once |
| `/menus` | `{ "bottom": 0.25, "left": false }` | 204: part of the height that the menus cover, for the subtitles to go above it, and whether a panel has the right, for them to go left |
| `/keys?known=D` | | what the hints name the buttons of (`remote` or `keyboard`; the page knows a controller by itself) once it is not D any more, or 204 |
| `/leave` | | 204, or 503 without a launcher |
| `/close`, `/focus` | | 204 |

`View` is `video.Playing` without `path`, with `serial`, `video` (another number for
each one opened), `error` (`""`, `"missing"`,
`"unreadable"`, `"engine"`), `ended`, `resumed` (seconds, when it did not start at 0),
`chapters` (`[{ title, time }]`) and `picture` (`{ width, height, hdr, codec, hardware }`).
`Settings`: `audioLanguage`, `subtitleLanguage` (`""` for none chosen yet, `"off"`),
`subtitleSize` (percent, 60 to 200), `subtitleDelay` and `audioDelay` (seconds, of this video only),
`fit` (`"whole"`, `"fill"`), `passthrough` (the receiver decodes the sound), `autoNext`.

## Learnt on the way

- `--d3d11-output-mode=window` is the only mode of mpv that shows a picture in a window that
  can be made transparent. `composition` shows black.
- In a corner, the picture must not be put below the menus, which are hidden: while the
  launcher puts the windows above everything, that can take them all back down.
- mpv must be a direct child of the player: `internal/sound` finds its sound that way.

## Development

`npm run dev`, then `/video.html?state=paused`: see `frontend/src/video/dev.ts`. The program, in
a normal window, without sound and with its own folder, which must hold `mpv\mpv.exe`:

```powershell
tivilauncher-video.exe --windowed --data=C:\some\folder --path=C:\Films\film.mkv
```

## Manual checklist

| # | Do | Expected |
| --- | --- | --- |
| 1 | OK on a video, without mpv | It asks, downloads with a bar, then plays |
| 2 | A film of 2 hours: stop in the middle, open it again | It resumes; Up goes back to the start |
| 3 | Back during the video | It goes on in the corner, over the list of files |
| 4 | Hold Home, OK on its card | Full screen again, with its sound |
| 5 | Settings > "Transparence des petites images" | What is behind shows through the corner |
| 6 | Home twice, then another application | The video is paused, and is still there |
| 7 | Subtitles: choose, size, delay, with a wide film | They change at once, never under the menus |
| 8 | 4K, HDR, HEVC 10 bits, and AV1 | Smooth. Options says whether the processor decodes it |
| 9 | "Son brut vers l'ampli" with a receiver | It shows Dolby or DTS |
| 10 | The last seconds of an episode | The next one, 8 seconds later |
| 11 | From a phone: play a file, seek, subtitles, corner, close | As on the TV |
| 12 | Unplug the USB drive of the video | A clear message, no black screen |
