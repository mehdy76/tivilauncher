# Sleep timer and evening mode

## Sleep timer

Power menu > Power > Sleep timer: 15, 30, 45, 60 or 90 minutes, or off. The menu shows what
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

By voice: "éteins la télé dans 30 minutes" (5 to 180 minutes, or "une heure") and
"annule la minuterie". "Éteins la télé" alone does nothing: it goes to the assistant.
Sleep is not a shut down: nothing is closed nor lost, and the delay leaves the time to
refuse.

There is no "at the end of the video": Windows only tells TiviLauncher whether something
plays, not reliably when it ends.

## Screen off and black screen

Power menu > Power, for music. Both cover the TV with black, above an application or the home
screen, and everything goes on playing. The next press only brings the picture back; the
volume and the media keys do not. "Turn off the screen" also asks Windows to
turn the screen off, so what the TV does without a signal is up to it: some stay on, and some
stop playing the sound that comes through HDMI, which the black screen avoids. On a PC with
modern standby, Windows would sleep: there, the screen is only black.

## Close the apps

Power menu > Power > "Fermer les applis", to turn the TV off while the PC stays on, with
nothing that plays. It closes what is open or starting (Twitch, the videos, YouTube,
Jellyfin, the browser...), stops the radio and returns to the home screen. Jellyfin and the
videos of the PC keep where the user was. Steam stays open behind, silent: a game or a
download may run. The PC does not sleep because of it, but the settings of Windows and a
sleep timer that runs still apply.

## Evening mode

Off by default. Settings > Appearance and language > Evening: between two hours (22:00
to 7:00, or from the sunset of the town of the weather), a darker theme (OLED black
by default) and less light. It covers TiviLauncher only: applications keep their own
picture. It changes under an application or after 10 seconds without a press. A theme
chosen by hand during the evening stays until it is over (and is forgotten if
TiviLauncher restarts).

In `launcher.json`, `ui.evening`, `ui.eveningFrom`, `ui.eveningUntil` and
`ui.eveningTheme` are written only once chosen; an older version refuses a file that
has them.

In the browser: `?menu=1&sleep=28`, `?sleep=1`, `?evening=1&from=00:00&until=23:59`.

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
- [ ] "Éteins la télé dans 30 minutes" from a video: the delay is said, the menu shows it.
- [ ] "Annule la minuterie": said, and the menu shows none.
- [ ] Muted before the last minute: still muted afterwards.
- [ ] A film in Jellyfin and a Twitch stream in the corner, then "Fermer les applis": the home
      screen alone, without a sound; the film resumes where it was.
- [ ] The same during a game of Steam: the game is still there, behind, silent.
- [ ] Evening mode from the next hour: the theme changes by itself; a theme chosen in the
      settings during the evening stays.
