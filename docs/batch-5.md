# Batch 5 checklist

Goal: the targets of section 8 of the specification, and Jellyfin on the home
screen. Follow "Jellyfin" in the [README](../README.md) first.

## Jellyfin

| # | Action | Expected |
|---|---|---|
| 1 | Focus on Jellyfin, then Down | A code; once entered in Jellyfin, two rows within a few seconds |
| 2 | OK on a title of "Reprendre" | Jellyfin opens and plays it where it was left |
| 3 | The same with Jellyfin already open on another title | It switches to the chosen one |
| 4 | Home after 2 minutes | It pauses, and the remaining time is updated within 10 s |
| 5 | OK on a title of "Derniers ajouts" | It plays from the start; a series plays its next episode |
| 6 | Network off, then on | The rows stay with a warning, then the warning goes |

## Settings

| # | Action | Expected |
|---|---|---|
| 7 | Power > "Réglages", change each value | It changes at once, and is kept after a restart |
| 8 | OK on "Compte Jellyfin", then "Se déconnecter" | Signed out, the preview is gone from the home screen |
| 9 | OK twice, or OK then Back | Nothing is signed out |

## Targets

| # | Measure | Target |
|---|---|---|
| 10 | `tivilauncher-bridge --diagnose`, 50 presses | p95 at most 100 ms |
| 11 | "usable" in `tivilauncher.log` after a start | At most 3 s |
| 12 | Bridge at rest, in the task manager | At most 1 % of CPU |
| 13 | Leave the PC on for 7 days, with sleep | Still works, nothing to do |
