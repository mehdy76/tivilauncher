# Sleep timer

Power menu > Sleep timer: 15, 30, 45, 60 or 90 minutes, or off. The menu shows what
is left under its name.

One minute before the end, a notice shows over any screen or application: "The TV turns
off in 1 min". OK keeps the TV on and stops the timer; Back only closes the notice.
During that minute the volume goes down, to a fifth of its level. It comes back if one
stays, or once the PC wakes. A volume changed during that minute is left as chosen.
At the end, what plays is paused and the PC sleeps, like with Sleep in the menu.

The timer is forgotten if the PC sleeps meanwhile, however it did: nothing from before
can put it to sleep again. It is also forgotten if TiviLauncher closes; no update and
no change of the settings restarts it while a timer runs. It never restarts nor shuts
down the PC.

There is no "at the end of the video": Windows only tells TiviLauncher whether something
plays, not reliably when it ends.

In the browser: `?menu=1&sleep=28` and `?sleep=1`.

## Checklist

No test sleeps the PC: these are by hand.

- [ ] Timer of 15 minutes over a video: after 14, the notice shows above it and the sound
      goes down; at 15 the PC sleeps. Woken, it shows the home screen, the video is
      paused and the volume is the former one, on the TV output.
- [ ] Again, and OK at the notice: the video goes on, the volume comes back.
- [ ] Back at the notice: it closes, the PC still sleeps.
- [ ] Timer running, then Sleep from the menu: once awake, nothing fires later.
- [ ] Timer running, then the button of the PC: once awake, nothing fires later.
- [ ] Timer off from the menu: no notice.
- [ ] Muted before the last minute: still muted afterwards.
