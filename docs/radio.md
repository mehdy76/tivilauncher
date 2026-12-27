# Radio

`internal/radio` keeps the stations, the favourites and the last one, in
`%LOCALAPPDATA%\TiviLauncher\radio.json`. It makes no sound: it says which station
should be heard, and the page plays it (`frontend/src/radio`), so it goes on behind
the home screen and the other screens of the launcher.

It stops when an application takes the screen or goes to the corner, and before one
starts. It pauses while the user speaks or an answer is read, and goes back to the
broadcast of the moment afterwards. Voice: "mets France Inter", "mets la radio" (the
last station), "arrête la radio", "pause".

A stream that breaks, or gives nothing for 14 s, is tried again after 2, 4, 8, 16, 30
then every 60 s. Without a network the player waits for it.

## Stations

The built-in ones are in `internal/radio/radio.go`. Others go in `launcher.json`:

```json
"radio": { "stations": [{ "name": "ICI Armorique", "url": "https://…" }] }
```

Use a direct MP3 or AAC stream, not a playlist nor HLS.

## Why the page fetches the stream itself

Given the address of a live stream, `<audio>` in WebView2 reads it for about a minute
before the first sound. The page therefore fetches it and hands the bytes over with
MediaSource (`feed.ts`), which starts at once. That needs the server to allow it
(CORS). Where it does not, as with a redirect without the header, `<audio>` reads the
stream itself and starts late. A hidden or never shown WebView2 loads no media at all.

No title of the current song: the streams of Radio France carry none, and the others
would need a second connection to read it.

## Manual checklist

- [ ] "Radio" is on the home screen; OK on a station: sound within a few seconds.
- [ ] Every built-in station is heard.
- [ ] OK again stops. Left, right, up and down move the focus.
- [ ] Hold OK: a star, and the station goes first. Restart: kept, as is the last station.
- [ ] Back: the radio goes on, and the line above the clock says what plays.
- [ ] Open News, the weather, the settings: it goes on.
- [ ] Let the screensaver start: it goes on.
- [ ] Open YouTube or Jellyfin, play a video, return to an open application: it stops.
- [ ] Microphone: it pauses, then resumes. "Baisse le son" does not stop it.
- [ ] Say "mets France Inter" without having pressed a key since the start, and again
      over an application (which is paused).
- [ ] The play and pause key of the remote stops it.
- [ ] Cut the network: said at once; restore it: it resumes.
- [ ] A station of `launcher.json` with a wrong address: "does not answer".
- [ ] Listen for more than 15 minutes without a break.
