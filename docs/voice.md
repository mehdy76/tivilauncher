# Voice

The microphone button records one sentence, and
[whisper.cpp](https://github.com/ggml-org/whisper.cpp) turns it into text on this
PC. The sound is only kept in memory and never leaves the PC. An order is carried
out; anything else is a question for the assistant. No sentence can stop or restart
the PC.

## Install the recognition

`tivilauncher-setup.exe` offers it, and installs the Visual C++ runtime if it is
missing. By hand, once per Windows account, not elevated (265 MB, or 840 MB with the accurate model):

```powershell
powershell -ExecutionPolicy Bypass -File .\tools\install-voice.ps1
```

It goes to `%LOCALAPPDATA%\TiviLauncher\whisper`; delete that folder to remove it.
`-From <folder>` uses files already downloaded, and
`-Model fast` or `-Model accurate` chooses the models: see below. If the script asks for the Visual C++
runtime, install it from the address it gives and run the script again.

An installation made before this version keeps working, a little slower: it lacks
`whisper-server.exe`. Run the script again to get it.

## What it understands

| | |
|---|---|
| Applications | "ouvre YouTube", "mets Twitch dans un coin", "ferme Jellyfin" |
| Volume | "monte le son", "coupe le son", "mets le son à 30" |
| What plays | "mets en pause", "reprends", "vidéo suivante", if the application tells Windows what it plays |
| Screens | "accueil", "retour", "ouvre Découvrir", "quelles sont les infos", "affiche les statistiques", "la météo de samedi" |
| Web | "va sur arte.tv", "ouvre Wikipédia", "cherche sur Internet la recette de la tarte Tatin" |
| Twitch | "cherche ZeratoR sur Twitch" |

One word too many, and the sentence goes to the assistant instead: `internal/voice/intent.go`.

## Names

No recognition knows the names of your channels and films. Two things help, both in
`internal/voice/names.go`:

- whisper is told the likely ones before it listens: the applications, the channels
  followed on Twitch and YouTube, the films and series of Jellyfin, the last results;
- what it wrote is compared by sound with those names: "kaméto" becomes "Kameto". Only
  where an order expects a name, and never when two names are as close.

The lists stay on the PC. They are read again every hour, when the button is pressed.

## Fast or accurate

@MODELS@

## Measures

@MEASURES@

## Which microphone

The one of the remote first, then the default one of Windows. For the latter,
Settings > Privacy & security > Microphone must allow desktop apps.

### Xiaomi `2717:32B2`: hold the button

The driver [xiaomi-remote-filter](https://github.com/mehdy76/xiaomi-remote-filter)
gives access to this microphone from version 1.1.0, **a beta**: it goes through an
interface that Windows does not document, so an update may cut it. `tivilauncher-setup.exe`
holds this version, and offers to replace an older one.

Hold the button and speak; releasing it ends the sentence. The recording starts with
the press, before the home screen shows. A short press, under half a second, goes to
the microphone of the PC, and so does an older driver. Any program of the PC can listen
to the remote while the button is held.

### Other remotes

Windows does not show the microphone of a remote. Android TV remotes send their
sound through a Bluetooth service called ATVV, which TiviLauncher reads itself.

| | |
|---|---|
| Known from other projects | The messages of ATVV 0.4 and 1.0, and that Xiaomi remotes `2717:32B8` use it, on Windows too |
| Checked here | The reading of these messages, with made up ones; the listing of Bluetooth services by Windows, with other devices |
| **Measured on the `2717:32B2`** (firmware 1027, 2026-12-26) | No ATVV service, even when the remote is asked again without the cache of Windows: only its name, its battery and its keys. Its HID descriptor is that of a plain keyboard, with 8 bytes per report and no room for sound. Without the beta of the driver, the microphone cannot be reached |
| **Not checked** | The sound itself, with a remote that has the service |
| Doubtful | Some Xiaomi remotes only give sound if the PC was already listening when the button was pressed. TiviLauncher only listens once it is pressed |

## Try the remote

From the project, with the remote paired. Quit TiviLauncher first.

```powershell
go build -o bin\tivilauncher-micprobe.exe .\cmd\tivilauncher-micprobe
```

| # | Action | Expected |
|---|---|---|
| 1 | Press a button of the remote, then run `.\bin\tivilauncher-micprobe.exe` | A list of services, one marked "le micro (ATVV)". This sends nothing to the remote |
| 2 | `.\bin\tivilauncher-micprobe.exe --record`, and follow the two tries | "le micro de la télécommande fonctionne comme TiviLauncher l'utilise" |
| 3 | Listen to the `micro-….wav` files | A clear voice, at the right speed |

If 1 shows no microphone, or 2 fails, the PC needs a microphone of its own. If only
the first try of 2 works, TiviLauncher must be changed: keep the report,
`micro-….txt`. The report holds the first messages of the remote and no address;
the `.wav` files hold your voice, so delete them afterwards.

## Checklist

| # | Action | Expected |
|---|---|---|
| 4 | Button, "ouvre YouTube" | YouTube opens 3 to 4 s after the end of the sentence (an estimate for an i5 of 2019) |
| 5 | "Monte le son", "coupe le son", "quel temps fait-il" | Done |
| 6 | "Cherche Zerator sur Twitch" | The search |
| 7 | "Qui a inventé le téléphone ?" | An answer of the assistant |
| 7b | "Lance" and a film of the Jellyfin library | It starts, or a few results show to choose from |
| 7c | Then "plutôt le deuxième", or "mets la suite" after a series | The other result; the next episode |
| 7d | "Mets le son à 30", then "mets en pause" over a video | Done |
| 7e | "Quel temps fera-t-il samedi", "quelles sont les infos", "va sur arte.tv" | The weather with Saturday chosen, the news, the browser |
| 7f | "Lance la dernière vidéo de" and a channel you follow, with an English name | The name is written as on YouTube |
| 7g | To the assistant: "quelles sont les infos du jour ?", then "et la météo demain ?" | Two or three headlines, then the forecast |
| 7h | Wait 4 minutes after a sentence, and look at the task manager | `whisper-server.exe` is gone |
| 7i | With both models installed, Settings > Voice and assistant > Speech recognition | Three choices; the accurate one is slower |
| 8 | "Éteins l'ordinateur" | Nothing is turned off |
| 9 | Button, then silence | It gives up after 6 s |
| 10 | With the driver 1.1.0, hold the button and speak at once, with YouTube in front | The first word is there. `tivilauncher.log` says `"through":"driver"` and `"lost":0` |
| 11 | The same, with a short press, then speak | The microphone of the PC listens |
| 12 | Turn Bluetooth off and on, or let the PC sleep, then dictate | It works without starting TiviLauncher again |
| 13 | Arrows and OK right after a dictation | No button lost or stuck |
