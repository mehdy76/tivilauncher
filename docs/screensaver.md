# Screensaver

Against burn-in on OLED. Settings > Screensaver: what it
shows, after how long (1, 2, 5, 10, 20 or 30 minutes, 5 by default), and "Try it now".
In `launcher.json`, `ui.saver` and `ui.saverDelay` are written only once chosen; an
older version refuses a file that has them.

`logo` (default), `clock`, `dvd`, `television`, `apps`, `stars`, `black`, `dim` (the page, darkened)
and `off`. `photos` shows too once a folder is chosen, see [photos](photos.md). After 30 minutes of any of them, all is black. With reduced animations (the
setting, or else Windows: see settings.md), `logo` does not move: it fades and comes back
elsewhere. The others show only once chosen, so they still move.

`television` is `television.webp`, a GIF of 20 seconds cut to the screen of its television, in
a loop. It sways slowly from side to side.

In the browser, `?saver=dvd` shows one at once. To add one: `frontend/src/saver`.

## Checklist

- [ ] After the delay on the home screen, the saver shows; any button only closes it,
      and the page is as it was.
- [ ] Home and Power close it too.
- [ ] Never over a video, during a dictation, an answer read aloud, an update, a code
      to sign in or an application starting.
- [ ] A small picture in a corner: the page dims, the picture stays.
- [ ] 30 minutes later, the screen is black.
- [ ] The TV and the PC still go to sleep on their own, as set in Windows.
- [ ] On the NUC in 4K, the moving savers do not stutter.
