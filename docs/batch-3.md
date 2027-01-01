# Batch 3 checklist

Goal: 5 restarts in a row that end on the home screen, and a way back to the
desktop. Follow "Start on the TV instead of the desktop" in the
[README](../README.md) first. Keep a keyboard at hand.

## Power menu, on any account

| # | Action | Expected |
|---|---|---|
| 1 | Power on the home screen | Menu on the right, focus on "Mettre en veille" |
| 2 | Down, up, then Back | The focus stops at both ends; the menu closes, home focus unchanged |
| 3 | Power during a video | The video pauses, the menu opens; Back returns to the video, paused |
| 4 | Power twice | The menu closes |
| 5 | Power, then Home, during a video | Home screen, no menu |
| 6 | "Mettre en veille", then wake the PC | Home screen, remote working, no password |
| 7 | "Éteindre", with YouTube open | The TV asks "Éteindre le PC ?" with "Annuler" focused; choosing "Éteindre" turns the PC off, and Windows asks nothing more |
| 8 | "Quitter vers le bureau" | The desktop, and no application left running |

## Instead of the desktop, on the TV account

| # | Action | Expected |
|---|---|---|
| 9 | `tivilauncher-shell install` on the only administrator account | Refused |
| 10 | `install` twice, then `status` | Same result twice; "starts on TiviLauncher", a rescue account |
| 11 | "Redémarrer", 5 times in a row | Home screen each time, no desktop, remote working |
| 12 | Volume + and - | The sound changes, and the bar of TiviLauncher, in the colours of the theme, shows at the top for 2 s, over an application too |
| 13 | "Quitter vers le bureau" | A complete desktop with its taskbar, not just a folder |
| 14 | Log off and on | Home screen again |
| 15 | Alt+F4 on the home screen, once | It comes back |
| 16 | Alt+F4 three times within a minute | The desktop |
| 17 | A program listed in `startup` | It runs after a restart, home screen in front |
| 18 | Log on with the other account | Its normal desktop |
| 19 | `tivilauncher-bridge uninstall` before `tivilauncher-shell uninstall` | Refused, naming the TV account |
| 20 | `tivilauncher-shell uninstall` twice, log off and on | The desktop |

`%LOCALAPPDATA%\TiviLauncher\logs\shell.log` tells why the launcher or the desktop was
started.
