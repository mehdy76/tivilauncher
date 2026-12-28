# Updates

A TV installs the releases of
[mehdy76/tivilauncher](https://github.com/mehdy76/tivilauncher) by itself.

## Once: the signing key

1. Create it: `go run ./cmd/tivilauncher-release keygen`. The private key goes to
   your user folder, outside the project; the public one to
   `internal/update/release.pub`. Commit the latter.
2. On GitHub: Settings > Secrets and variables > Actions > New repository secret,
   named `TIVILAUNCHER_RELEASE_KEY`, with the content of the private key file.
3. Keep a copy of the private key in a password manager, then delete the file.
   GitHub never shows a secret again. Without the key, every TV must be
   reinstalled by hand with a new one.

## Once: the Twitch identifier

Add a second secret, `TIVILAUNCHER_TWITCH_CLIENT_ID`, with the Client ID of the
Twitch application, see the README. Without it a release still works, but each
user has to enter their own identifier.

## Once: the Google identifier

For YouTube, add `TIVILAUNCHER_GOOGLE_CLIENT_ID` and
`TIVILAUNCHER_GOOGLE_CLIENT_SECRET`, both or neither, see the README. Anyone can
read them in the published programs, and all the users then share the 10,000
requests that Google gives each day. Without them, each user enters their own.

## Each version

Write what is new in `docs/releases/1.0.0.md`: a list under "## Français", the same under
"## English", 20 lines at most, a line for each thing. The TV shows it before it installs,
and GitHub shows the whole file. Without it, nothing is published.

```powershell
git tag v1.0.0
git push origin v1.0.0
```

GitHub checks, builds, signs and publishes it. Nothing is published if a check
fails. Other pushes only check and build; the programs are kept for 14 days with
the run, unsigned.

## The first installation

A TV can only update an installed release: download `tivilauncher-setup.exe` from
the release and open it.

Commit `release.pub` before building: a version only accepts updates signed with
the key it was built with.

## What happens on the TV

- The launcher looks for a release once a day and downloads it.
- The home screen says that it is there. Menu > "Nouvelle version", or Settings > "Système" >
  "Mise à jour", shows what is new, and asks before it installs.
- With "Mises à jour automatiques", off by default, it also installs by itself when the home
  screen is shown, nothing plays and no key was pressed for 30 minutes. It delays sleep for
  that half hour. Once on, `launcher.json` has `autoUpdate`, which older versions refuse. A PC put to sleep before that waits for the next time.
- The elevated `TiviLauncherUpdate` task checks the signature and the version, and
  replaces the programs. If the bridge or the home screen of the new version does
  not start, or if the power is cut meanwhile, the previous version comes back,
  and that release is not tried again by itself. The log is `C:\Program Files\TiviLauncher\logs\update.log`.
- Only programs are updated, and the extension for the cookies that the updater holds. Run the installer again for a release that changes the
  scheduled tasks or the driver of the remote; its notes must say so.

- Outside the TV account, on the normal desktop, nothing starts the launcher again
  after a failed update: start it by hand.

## Checklist

| # | Action | Expected |
|---|---|---|
| 1 | Install 1.0.0 with its installer, open Settings > "Système" | "1.0.0, à jour" |
| 2 | Publish 1.0.1, then Settings > "Système" > "Vérifier maintenant" | "Installer la 1.0.1" after the download |
| 3 | OK, read what is new, "Installer" | The home screen comes back within a minute, on 1.0.1; the remote works |
| 4 | Publish 1.0.2 and leave the TV on the home screen | Announced there, not installed. With "Mises à jour automatiques", installed after about half an hour |
| 5 | The same with a video playing | Nothing is installed |
| 6 | Cut the power while "Installation" shows | After the restart, the home screen and the remote work |
| 7 | Windows Settings > Installed apps > TiviLauncher > Uninstall | The window asks, then the programs, the Start menu entries and both tasks are gone |
| 8 | Install again | The settings are still there |

## On Linux

A release also holds the package, `tivilauncher_<version>_amd64.deb`, and its own signed
description. `tivilauncher-update` runs as the user, and gives both through a pipe to itself
as root, by polkit, without a password for the active session. Root checks the signature and
that the version is newer, installs with `apt-get`, and waits for the home screen of the new
version. Otherwise it puts the previous package back; `tivilauncher-recover.service` does so
after a power cut.
