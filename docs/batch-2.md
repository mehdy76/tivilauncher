# Batch 2 checklist

Goal: an evening of YouTube and Jellyfin without keyboard or mouse. The bridge
must be running. Start with `.\bin\tivilauncher.exe`.

| # | Action | Expected |
|---|---|---|
| 1 | Start the launcher | Home within 3 s, whole screen covered, no taskbar, no pointer |
| 2 | Left and right | The focus follows at once and stops at both ends |
| 3 | OK on YouTube | "Ouverture de YouTube…", then YouTube full screen |
| 4 | In YouTube: arrows, OK, Back | Usable throughout, Back goes one level up |
| 5 | Play a video, press Home | Home at once, sound stopped, focus still on YouTube, "En pause" |
| 6 | OK | The same video, where it was |
| 7 | Same as 3 to 6 with Jellyfin | Same |
| 8 | Close an application with its own menu | Home comes back by itself |
| 9 | Press OK, then Back while it is opening | Back on the home screen, the application does not pop up |
| 10 | Stop the bridge (`tivilauncher-bridge stop`, elevated) | Alert at the top within about 2 s, gone after `start` |
| 11 | Disconnect the network | Alert at the top; Jellyfin and YouTube can still be selected |
| 12 | Leave home untouched for 5 minutes | It dims; the first press only wakes it |
| 13 | Set `"theme": "graphite"`, `"layout": "shelf"`, `"language": "en"`, restart | All three change, everything still works |
| 14 | Write an invalid `launcher.json`, restart | Alert at the top, default applications |
| 15 | Alt+F4 on home | The launcher and its applications close, none left in Task Manager |

Power is covered by [batch 3](batch-3.md).
