# Several applications at once

One application fills the screen, at most one more plays in a corner, and the others
wait behind, paused. Only one is heard.

| Press | Over an application | On the home screen |
| --- | --- | --- |
| Hold Home | The list of the open applications | The same, over the application behind, if there is one |
| Hold OK | The application gets it | The options of the application |
| Home | The home screen over the video, which goes on; again: the video pauses | |
| Back | The application gets it | Back to the video, when there is one behind |
| Microphone | The answer shows over the video, which is silent while you speak | As before |

In the list, OK goes to the application (hold Home, then OK: the previous one), Down
offers the corner and closing. What was said aloud and would replace or close
something waits 3 seconds, for Back to refuse it.

## How it works

- `internal/stage` decides what shows, where, and what is heard. It is plain Go.
- `cmd/tivilauncher/multitask_windows.go` makes Windows follow it, from one goroutine
  (`director`), and offers the methods to the page. It repeats the sound and the pauses
  every 2 seconds: a video may start late, or follow another.
- `internal/apps` moves and closes windows, and draws the live pictures of the list
  (DWM thumbnails, above the page). `internal/sound` silences one program.
- The home window itself is laid over the application, transparent. Go waits for the page
  to have drawn a layer (`LayerReady`) before it raises the window.

Learnt on the real applications:

- VacuumTube refuses to be moved unless `SWP_NOSENDCHANGING` is set.
- A window over a Chromium video stops its picture, unless it is a tool window
  (`WS_EX_TOOLWINDOW`).
- A covered Chromium window draws nothing, so its live picture is black, unless
  `CalculateNativeWinOcclusion` is disabled. A `launcher.json` with its own `args` for
  YouTube needs `--disable-features=CalculateNativeWinOcclusion` too.
- Windows remembers that a program was muted: the sound is set again whenever one opens.

## Manual checklist

| # | Do | Expected |
| --- | --- | --- |
| 1 | YouTube playing: hold Home | The list slides over the video, which goes on |
| 2 | Home twice, open a Twitch stream, hold Home, then OK | YouTube again, where it was, with its sound |
| 3 | Hold Home, Down, "Dans un coin" | A small picture, silent; the other application takes the screen |
| 4 | Hold Home, go to the small picture, Down, "Déplacer", arrows, OK | It goes where asked; Back would put it back |
| 5 | Hold Home, OK on the small picture | They change places, and so does the sound |
| 6 | Home, once, short | It acts on release: the home screen over the video, which goes on. Back returns to it |
| 7 | Home, twice | The video is paused. The small picture is heard |
| 8 | A film in Jellyfin: corner, full screen, Home twice, back | No stop, same place, same picture |
| 9 | Microphone over a video: a question, then "ferme YouTube", then Back | The answer over the video; nothing closes |
| 10 | Close the last application from the list | The home screen |
| 11 | Presses of OK in each application, then long ones | A press acts at once, and a long one reaches the application |
| 12 | End `tivilauncher.exe` with a small picture showing, start again | Every application has its sound |
