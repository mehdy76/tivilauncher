# Files

A tile of the home screen looks through the files of the PC, on the TV and on a phone.
Files can be renamed and deleted there, and go from the PC to a phone and back. Nothing is
copied or moved. OK plays a [video](video.md), shows a [picture](photos.md), and tells about any
other file.

**Videos** and **Photos** are the same explorer: one page, `FilesPage`, with a description of each
in `frontend/src/modules/files/explorers.ts` (places, kind of file, order). The favourites are the
same in the three, and all of them ask the module `files` in Go. The phones are in Files only.

## What shows

- **First screen**: the favourite folders, the drives with their free space, and the usual
  folders of the account. A drive that does not answer says so, the others do not wait.
  A USB drive appears by itself.
- **A folder**: its folders first, then its files, with the size, the date and the path.
  Hidden files are off by default.

| Key | On the TV |
|---|---|
| Arrows | move; held, faster and faster |
| OK | open the folder, play the video, show the picture, or the details of another file |
| Right | details, sort, hidden files, favourite, rename, delete |
| Back | up one level, on the folder that was left |

The order and the hidden files are kept until the launcher stops. The favourites are kept,
and follow a folder renamed here.

## Rename and delete

- The end of a name (`.mkv`) stays. A name already taken is refused, nothing is replaced.
- Deleting always asks, with "Annuler" focused. It goes to the recycle bin of Windows. Where
  there is none (network drive, most USB drives, a file too big for it), a second question
  says that it is **for good**.
- Drives, Windows, the programs, `ProgramData`, `AppData`, the folders of the accounts and the
  usual folders themselves cannot be changed, nor a folder that holds one of them. On the TV, the
  folders chosen for the photos neither.

## Phones

**Off by default**: Files, last card of the first screen, "Accès aux fichiers". Then every
[paired phone](phone.md) can look, download, send, rename and delete, until it is turned
off there. A phone cannot turn it on.

- **On the phone**: "Fichiers du PC" in Watch (tabs and drawer), or the tile (doors).
- "Regarder sur la TV", on the sheet of a video, plays it there. Only what the phone may see.
- A phone never sees what is hidden, a system file, or a name that starts with a dot, nor
  Windows, the programs, `ProgramData` and `AppData`, even through a link.
- **Sent files** never replace one: `photo (2).jpg`. The size is checked, 500 MB stay free on the
  disk, and a file cut on its way leaves nothing.
- The page must stay open, with the screen on, while it sends. A download goes on alone.
- The address of a download has a random ticket of 12 hours, and works only for a paired
  phone. Disconnecting the phones stops what is on its way.

## Limits

- 20,000 items a folder; the screen says when there are more.
- A folder has 20 s to answer, a drive 6 s. A change that takes more than 90 s goes on, and
  the screen says so.
- Once a favourite is chosen or the phones are allowed, `launcher.json` has a `files` part, which
  versions without it refuse: remove it before going back to one.
- What OK does on a file is decided in one place, `actionOf` in
  `frontend/src/modules/files/files.ts`.

## Checklist

- [ ] The drives of the PC, a USB drive plugged in then pulled out while its folder shows.
- [ ] A network drive switched off: the screen stays quick and says it is offline.
- [ ] `C:\Windows\System32`: opens at once, holding an arrow stays smooth.
- [ ] **With a file made for it**: delete, then find it in the recycle bin of Windows. Not
      yet tried for real.
- [ ] The same on a USB drive: the second question comes, "Annuler" keeps the file.
- [ ] iPhone and Android: download a photo and a film, send several, lock the phone in the middle.
- [ ] Phones not allowed: the page of the phone says where to allow them.
