# Voice

The microphone button records one sentence, and
[whisper.cpp](https://github.com/ggml-org/whisper.cpp) turns it into text on this
PC. The sound is only kept in memory and never leaves the PC. An order is carried
out; anything else is a question for the assistant. No sentence can stop or restart
the PC, nor put it to sleep at once. A sentence can start the
[sleep timer](evening.md), of 5 minutes at least: the TV says so, warns again one
minute before, and one button or one sentence cancels it.

## Install the recognition

`tivilauncher-setup.exe` offers it, and installs the Visual C++ runtime if it is
missing. By hand, once per Windows account, not elevated (265 MB, or 840 MB with the
accurate model):

```powershell
powershell -ExecutionPolicy Bypass -File .\tools\install-voice.ps1
```

It goes to `%LOCALAPPDATA%\TiviLauncher\whisper`; delete that folder to remove it.
`-From <folder>` uses files already downloaded. `-Model fast` or `-Model accurate`
chooses the models: see below. If the script asks for the Visual C++ runtime, install it
from the address it gives and run the script again.

An installation made before this version keeps working, a little slower: it lacks
`whisper-server.exe`. Run the script again to get it.

## What it understands

| | |
|---|---|
| Applications | "ouvre YouTube", "mets Twitch dans un coin", "ferme Jellyfin" |
| Volume | "monte le son", "coupe le son", "mets le son à 30" |
| What plays | "mets en pause", "reprends", "vidéo suivante", if the application tells Windows what it plays |
| Screens | "accueil", "retour", "ouvre Discover", "quelles sont les infos", "affiche les statistiques", "la météo de samedi" |
| Web | "va sur arte.tv", "ouvre Wikipédia", "ouvre" and the name of a favourite, "cherche sur Internet la recette de la tarte Tatin" |
| Twitch | "cherche ZeratoR sur Twitch" |
| Noises | "fais un bruit de vache", "imite un chien", "bruit de tondeuse", "refais le bruit": Groq writes them, see `internal/noise` |
| Sleep timer | "éteins la télé dans 30 minutes", "mets en veille dans une heure", "annule la minuterie" |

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

| Choice | Model | Download |
|---|---|---|
| Fast | `small`, q8_0 | 265 MB |
| Accurate | `large-v3-turbo`, q5_0 | 574 MB more |

By default the script only installs the accurate one from 12 cores up: below, it is too
slow for "monte le son". `-Model accurate` installs it anyway. With both, Settings >
Voice and assistant > Speech recognition chooses; "Automatic" follows the same rule.

`whisper-server.exe` loads the model when the button is pressed, listens on this PC
only, and ends after 3 minutes without a sentence: the memory is given back.

## Measures

65 French sentences, orders and names, said by the voices of [speech.md](speech.md), as
they are and with a fan, quietly, in a room with echo, and over a film. **These voices
are easier to understand than people**: use the numbers to compare, not as a promise.
On a Ryzen 7 3800X, 2026-12-27; the times are after the end of the sentence.

| | Wrong words | Right order | Right names | Half under |
|---|---|---|---|---|
| Before, fast model, all sounds | 30.5 % | 39 % | 53 % | 1.4 s |
| **Now, fast model, all sounds** | 22.7 % | 72 % | 72 % | 1.3 s |
| Before, clear sound | 14.9 % | 51 % | 69 % | 1.0 s |
| **Now, clear sound** | 9.6 % | 86 % | 86 % | 1.3 s |
| Now, accurate model, clear sound | 6.0 % | 94 % | 88 % | 6.0 s |
| Before, over a film | 57.0 % | 26 % | 37 % | |
| Now, over a film | 49.6 % | 52 % | 55 % | |
| Now, accurate model, over a film | 163 %, it writes the film too | 37 % | 67 % | 6.1 s |

Part of the gain in orders is that several did not exist before. With 4 threads the fast
model takes 1.6 s here; on a NUC 8 (i5-8259U) that should be 2 to 3 s, **an estimate**,
and the accurate model over 10 s.

- Kept: the likely names, the correction, a wider window for short sentences
  (`audio_ctx` 768), a search among 5 sentences, whisper-server.
- Tried and dropped: a high-pass filter and silence before the sentence (no gain),
  `base` (26 % of wrong words), `small` q5_1 (slower, no better). whisper.cpp publishes
  no build for Vulkan.
- Over a film, the end of the sentence is not found: the recording lasts 15 s. Other
  thresholds cut sentences short. Hold the button of the remote, or pause first.

To measure again (nothing is played):

```powershell
go test ./internal/speech -run TestLiveCorpus -v -corpus <project>\internal\voice\testdata\phrases.tsv -out <folder> -live <speech folder>
go test ./internal/voice -run TestLiveMeasure -v -timeout 2h -corpus <folder> -whisper <whisper folder> -wrong
```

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
