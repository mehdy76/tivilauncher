# Several applications at once

One application fills the screen, at most one more plays in a corner, and the others
wait behind, paused. Only one is heard.

| Press | Over an application | On the home screen |
| --- | --- | --- |
| Hold Home | The list of the open applications | The same, over the application behind; without one, over the home screen |
| Hold OK | The application gets it | The options of the application |
| Home | The home screen over the video, which goes on; again: the video pauses | What is heard behind pauses |
| Back | The application gets it | Back to the video, when there is one behind |
| Microphone | The answer shows over the video, which is silent while you speak | As before |

Holding Home always opens the list. Over the home screen, without a main application, Back,
Home or "Open something else" close it and what is heard stays as it was; with nothing open, it
says so. Closing the last application from the list returns to the home screen.

A sentence at the top right of the list says what OK does with what is chosen, and the hint at
the bottom follows it, on a card as on a button under it.

In the list, OK goes to the application (hold Home, then OK: the previous one), Down
offers the corner, putting away and closing. "Réduire" takes the application off the screen: it
stays open behind, paused, and only comes back when it is chosen again. Each stream that the Twitch player shows has its own card:
OK fills the screen with it while the others go on behind, without sound, and Down also
opens the panel of the streams or closes only that one. "Tous à l'écran" is the way back
from one stream in full screen: they share the screen again, as the user laid them out, or as
a mosaic when that layout hides them. Settings > Accounts and services >
Twitch groups them in one card, with a list to choose from. What was said aloud and would replace or close
something waits 3 seconds, for Back to refuse it.

What was heard goes on behind a screen of the launcher (Seerr, the assistant, the news, the
settings...) and behind the browser, until something else is heard: another application, a
station of the radio, or a page of the browser that makes a sound for almost a second. It
does not start again by itself. The radio follows the same rule behind the browser.

A video of the PC is one application more: it goes to the corner, behind and back like the
others, and its card shows how far it is. See [video](video.md).

## How it works

- `internal/stage` decides what shows, where, and what is heard. It is plain Go.
- `cmd/tivilauncher/multitask_windows.go` makes Windows follow it, from one goroutine
  (`director`), and offers the methods to the page. It repeats the sound and the pauses
  every 2 seconds: a video may start late, or follow another.
- `internal/apps` moves and closes windows, and draws the live pictures of the list
  (DWM thumbnails, above the page). `internal/sound` silences one program.
- `ui.transparency` (Settings > Appearance and language) shows what is behind the small pictures
  through them: `Fade` makes the window of the application a layered one, only while it is in the
  corner. The streams of the Twitch player are windows of its own, so the launcher only tells it
  the value (a window property, `SetTransparency`) and the player fades those that are over the
  main one. In the corner its windows are piled up: only the first stream is drawn, and the
  others go on playing, fully transparent.
- The player of Twitch and the browser are not paused through the media sessions of Windows,
  which match both to the same `msedgewebview2.exe`. The launcher marks their window
  (`apps.SetResting`), and each pauses its own videos, then starts again only those it paused.
- The main window of the player and of the browser is put back if it does not fill the
  screen: Wails may centre it after it was placed. The director tries 3 times in a row.
- An application that the radio silenced plays again once it is chosen (`silenced`).
- `Stage.Keep` and `Stage.Quiet` are what goes on behind. While the browser covers something
  that is heard, the director looks at the level of its sound (`sound.Heard`) every 400 ms.
- The home window itself is laid over the application, transparent. Go waits for the page
  to have drawn a layer (`LayerReady`) before it raises the window.

Learnt on the real applications:

- VacuumTube refuses to be moved unless `SWP_NOSENDCHANGING` is set.
- Without the focus, VacuumTube goes on drawing at the size of the screen, so its corner shows
  only a part of the picture, unless it is asked for the new size before it is imposed.
- When it loses the focus in a corner, it goes back to full screen by itself. The director puts
  it back, within 2 seconds.
- A window over a Chromium video stops its picture, unless it is a tool window
  (`WS_EX_TOOLWINDOW`).
- A covered Chromium window draws nothing, so its live picture is black, unless
  `CalculateNativeWinOcclusion` is disabled. A `launcher.json` with its own `args` for
  YouTube needs `--disable-features=CalculateNativeWinOcclusion` too.
- A window that becomes "topmost" goes below those that already were, such as a game in full
  screen: it has to be asked twice (`OnTop`). SDL, for Steam and many games, also makes its window
  an ordinary one again when it shows it. `KeepOnTop` looks at it every 2 seconds.
- Sorting the windows of a program under one of its own takes them all below "topmost" when the
  launcher puts them there at the same time. It happens now and then to the player of Twitch, which
  now looks at it afterwards.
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
| 13 | Two Twitch streams, hold Home, then OK | The other stream fills the screen, with its sound; the first one goes on behind |
| 14 | The same, then Down, "Fermer ce direct" | Only that stream closes, and the list stays |
| 14b | Three Twitch streams, hold Home, OK on another one, then hold Home, Down, "Tous à l'écran" | The three streams share the screen again, without a new advertisement |
| 15 | YouTube playing: hold Home, Down, "Dans un coin", then open something else | The whole picture of YouTube in the corner, not a part of it |
| 16 | YouTube in the corner over a stream, Settings > "Transparence des petites images" | The corner changes at once, and is opaque again in full screen |
| 17 | The same with two streams, the small one over the main one, then the player in the corner | The small stream is transparent, then only the main stream shows |
| 18 | YouTube playing: Home, then Seerr, the assistant, the news | The sound goes on; Home, then Home again: it pauses |
| 19 | YouTube playing: Home, the browser, then a video in a page | YouTube is heard until the video of the page is, then pauses |
| 20 | Nothing open: hold Home on the home screen, then in the settings | "Aucune application ouverte" over the home screen, never the desktop; OK or Back closes it |
| 21 | YouTube only in the corner: hold Home | Its card over the home screen, the small picture away from the list, the sound unchanged |
| 22 | The same, then Back, Home, or OK on "Ouvrir l'accueil" | The home screen, and the small picture still heard |
| 23 | YouTube playing: hold Home, Down, "Réduire" | The home screen; YouTube is paused, and in the list |
| 24 | The same from a corner, over a stream, then close the stream | The stream goes on; then the home screen, not YouTube |
| 25 | Two streams and YouTube: from one to the other ten times, then after 10 minutes on YouTube | The streams fill the screen each time, and play again |
| 26 | A video in the browser, "Réduire", then back | It is paused, then plays again; a video that the user had paused stays so |
| 27 | YouTube in the corner, start a radio, then choose YouTube | It plays again |
| 28 | Hold Home, go over the cards and the buttons | The sentence at the top says what OK does |
