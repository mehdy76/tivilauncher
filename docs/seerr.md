# Seerr

A tile of the home screen shows the films and the series that a
[Seerr](https://github.com/seerr-team/seerr) server knows, and requests them there.
Overseerr and Jellyseerr, which Seerr goes on from, speak nearly the same language but
were not tried.

## Connect the server

Open the tile, or Settings: the address first, then the key, found in Seerr under
Settings > General > API Key. The key is long: paste it from the page of the phone
remote, or from a keyboard.

- `192.168.1.10` or `nas` is enough at home: port 5055 is tried, then 80. Outside the
  local network, `https` is required, for the key not to travel in clear.
- A certificate that Windows does not trust is refused.
- The address is in `launcher.json` (`"seerr": {"url": …}`); the key is encrypted for the
  Windows account in `%LOCALAPPDATA%\TiviLauncher\seerr.secret`. It is never logged,
  never given to the page, and only sent to the server it was typed for.

**The key acts as the administrator of Seerr.** What is requested from the TV is thus
approved at once and has no quota: anybody holding the remote can start a download.

## What a title tells

Its dates, who made it, who plays in it, and its ratings: TMDB, and Rotten Tomatoes and
IMDb when Seerr has them. The phone shows more than the TV. The dates of a film are
those of France in French and of the United States in English, else the first one of TMDB.

## In Discover

Two rows of popular films and series, without those that are there or asked for already. They
are read again every 6 hours. OK opens the page of the title, where it can be requested.
Settings > Home and applications > Content of Discover turns them off.

## Limits

- The quality is one of the profiles of the default Radarr or Sonarr. "By default" sends
  none, for the rules of Seerr to apply (anime, for example). The folder is not a choice.
- 4K shows when Seerr has a default 4K server. Seerr follows that version on its own: a
  film may be there in HD and still be requested in 4K.
- Only a request that waits for approval can be withdrawn here: withdrawing it later
  would not stop the download.
- With "CSRF protection" on, in the network settings of Seerr, the server refuses requests.
- Posters come from `image.tmdb.org`, as in Seerr.
- Once a server is chosen, or any setting is saved, `launcher.json` has a `seerr` part,
  which versions without it refuse (see `launcher.backup.json`).

## Checklist

- [ ] Without a server, the screen says how to connect one.
- [ ] Wrong address, wrong key, server off: each says what happened.
- [ ] A film and a series show their dates and their ratings.
- [ ] Request a film, then a season of a series: both are in Seerr with the right seasons.
- [ ] Request a film with another quality: Radarr has it with that profile.
- [ ] A download in progress shows its percentage in the requests.
- [ ] Server switched off while browsing: what is shown stays, OK tries again once it is back.
- [ ] Holding an arrow through several pages stays smooth on the NUC.
