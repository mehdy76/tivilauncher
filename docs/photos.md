# Photos

A tile of the home screen shows the photos of folders chosen on the PC. Nothing
is ever written, renamed or deleted in them.

## Choose the folders

Start menu, "Configurer TiviLauncher", part "Photos". "Ajouter un dossier…", or
type the path of a share (`\\device\share`). The launcher starts again by itself
when nothing is open. A share that asks for a password must already be open for
the account (save it in Windows).

## What shows

- Every folder that holds photos is an album, at any depth (12 at most), the one
  with the latest photo first. Inside, the photos go from the oldest to the latest,
  by the date the camera wrote, else by the date of the file.
- JPEG, PNG and WebP. HEIC (iPhone) is not shown, only counted: WebView2 does not
  decode it.
- Folders reached through a link or a junction are not followed. Folders starting
  with a dot, `@eaDir` and the recycle bins are left out.

| Key | Albums and grid | One photo |
|---|---|---|
| Arrows | move | left and right: previous, next |
| OK | open | play or pause the slideshow (8 s a photo) |
| Back | up one level | back to the grid |

The slideshow goes round, and pauses after an hour without a key, for the
screensaver to protect the screen.

## Screensaver

"Photos" appears in the screensavers once a folder is chosen: a photo taken at
random every 20 s, darkened, never quite at the same place, then all black after
30 minutes like the others. On an OLED screen it wears far more than the other
screensavers.

## Limits

- Small pictures are made when first seen, two at a time (one on a small PC), and
  kept in `%LOCALAPPDATA%\TiviLauncher\photos`, 400 MB at most. WebP has none:
  the original is shown.
- 100,000 photos at most. Cloud files that are not on the PC are dated by their
  file, not to download them all; showing one downloads it.
- A new photo is noticed when the screen is opened again, after two minutes.
- Once a folder is chosen, `launcher.json` has a `photos` part, which versions
  without it refuse: remove it before going back to one.

## Checklist

- [ ] Without a folder, the screen says how to choose one, and "Photos" is not
      among the screensavers.
- [ ] A local folder, then a share: albums, grid, photo.
- [ ] A photo held upright shows upright, in the grid and in full.
- [ ] 20,000 photos on the NUC: the screen opens at once, holding an arrow stays
      smooth, small pictures follow.
- [ ] Share switched off: "the folders do not answer", OK tries again.
- [ ] Slideshow: OK starts and stops it, Home leaves it.
- [ ] Screensaver "Photos": fade, position, black after 30 minutes.
- [ ] The folders are unchanged afterwards.
