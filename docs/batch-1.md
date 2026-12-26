# Batch 1 checklist

Manual checks on the target PC. Automated tests cover the logic; these cover
what needs the real remote, elevation or a restart.

| # | Action | Expected |
|---|---|---|
| 1 | Elevated: `.\bin\tivilauncher-bridge.exe install` | Ends with "Installed ... and running" |
| 2 | Press OK, arrows and volume in Notepad | Right effect, no window or flash from the bridge |
| 3 | Hold an arrow, then volume + | Repeats after about 0.4 s, stops on release |
| 4 | Type on a real keyboard, right arrow included | Everything arrives, right arrow at most 0.3 s late |
| 5 | On that keyboard, quick Ctrl+Right and Shift+Right in Notepad | Word jump and selection work |
| 6 | Bring an elevated window to the front, press arrows | They work |
| 7 | Restart Windows, log on, press buttons | They work without doing anything |
| 8 | Sleep for 5 minutes, resume, press OK, Home, Mic, then arrows | They work, and no stray right arrow |
| 9 | Turn Bluetooth off and on, wake the remote | They work again |
| 10 | Run `install` again | Succeeds, configuration kept |
| 11 | `status` | Four times yes/on |

After 8 and 9, `C:\Program Files\TiviLauncher\logs\bridge.log` tells whether the
bridge had to restart the trace or reinstall the hook.
