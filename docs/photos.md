# Photos

A tile of the home screen looks through the photos of the PC: the explorer of
[Files](files.md), with a grid. The panel on the right can rename and delete, after a
question, as in Files.

## Choose folders

Optional: the screen then starts with them, and the screensaver has something to show. It is
also the way to a share of the network without a letter. Settings > Photos > "Ajouter un dossier",
or "Écrire le chemin" for a share (`\\device\share`). It shows once TiviLauncher has restarted,
which the TV asks. A share that asks for a password must already be open for
the account (save it in Windows).

## What shows

- **First screen**: the chosen folders, the favourites, Images, Téléchargements and Bureau, then
  the drives.
- **A folder**: its folders first, by name, each with a picture found in it or one level below,
  then its photos, the oldest first. The date is that of the file, and that of the camera in the
  chosen folders, which are read in advance. One photo alone always tells that of the camera.
- JPEG, PNG, WebP, GIF, BMP and AVIF. HEIC (iPhone), RAW and TIFF are only counted: WebView2 does
  not decode them.

| Key | Grid | One photo |
|---|---|---|
| Arrows | move | left and right: previous, next |
| Right, at the end of a line | details, sort, favourite, rename, delete | |
| OK | open | play or pause the slideshow (8 s a photo) |
| Back | up one level | back to the grid, on that photo |

The slideshow goes round, and pauses after an hour without a key, for the
screensaver to protect the screen.

## Screensaver

"Photos" appears in the screensavers once a folder is chosen: a photo taken at
random every 20 s, darkened, never quite at the same place, then all black after
30 minutes like the others. On an OLED screen it wears far more than the other
screensavers. It takes JPEG, PNG and WebP in the chosen folders and under them, 12 levels
at most, but not behind a link, nor in folders that start with a dot, `@eaDir` or the recycle bins.

## Limits

- Small pictures are made when first seen, two at a time (one on a small PC), and
  kept in `%LOCALAPPDATA%\TiviLauncher\photos`, 400 MB at most. WebP, GIF, BMP
  and AVIF have none: the original is shown.
- The page asks for a picture by an id, never by a path. The last 45,000 listed at least are known.
  Phones are told neither those ids nor the chosen folders.
- 20,000 items a folder on the screen, 100,000 photos for the screensaver. Cloud files that are not on the PC are dated by their
  file, not to download them all; showing one downloads it. None is a cover.
- Once a folder is chosen, `launcher.json` has a `photos` part, which versions
  without it refuse: remove it before going back to one.

## Checklist

- [ ] Without a chosen folder, the screen has the usual folders and the drives, and "Photos"
      is not among the screensavers.
- [ ] A local folder, then a share: covers, grid, photo.
- [ ] A photo held upright shows upright, in the grid and in full.
- [ ] 20,000 photos on the NUC: the screen opens at once, holding an arrow stays
      smooth, small pictures follow.
- [ ] Share switched off: the folder says so, OK tries again.
- [ ] Slideshow: OK starts and stops it, Home leaves it.
- [ ] Screensaver "Photos": fade, position, black after 30 minutes.
