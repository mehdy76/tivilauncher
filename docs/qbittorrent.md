# qBittorrent

Shows the downloads of a qBittorrent server, on this PC or another one at home: what is
in progress, how fast, how long is left, what is stuck. It can pause and resume a
torrent. It adds and deletes nothing: Sonarr, Radarr and the others do that.

## Set up

In qBittorrent, turn on Settings > Web UI. Then either:

- on the PC, `tivilauncher-config` > qBittorrent: address, user, password, Connect;
- or on the TV, open the qBittorrent tile and press OK.

A server that lets this PC in without a password ("bypass authentication", in the same
settings of qBittorrent) needs only its address. Nothing is kept unless it works.

The address is in `launcher.json` (`"qbittorrent": { "url": "http://nas:8080" }`). The user
and the password are in `%LOCALAPPDATA%\TiviLauncher\qbittorrent.secret`, which only the
same Windows account can decrypt. Plain `http` is accepted for the local network only.

## With the remote

| Key | In the list | In the details |
|---|---|---|
| Up, Down | another download | another action |
| Left, Right | another filter: all, in progress, finished, to check | |
| OK | details, with Pause or Resume focused | does it |
| Back | home | the list |

Discover shows up to six downloads: the unfinished ones, or those of the last 24 hours. OK
opens the details of one. Settings > Home and applications > Content of Discover turns it off.

The focus stays on the same torrent when the list moves. Voice: "ouvre les
téléchargements", "où en sont mes téléchargements". The assistant can be asked too.

## How it works

`internal/qbittorrent` speaks the WebUI API v2, of versions 4.1 to 5.2, which renamed
"pause" and "resume" to "stop" and "start". It asks every 2 s while the screen shows,
every 10 s on the home screen, and once a minute otherwise. At most 200 torrents are given to the page: the unfinished ones,
then the latest.

qBittorrent bans an address for an hour after 5 failed logins. So a user and password that
were refused are never sent again by themselves, not even after a restart: connect again.
During a ban, which another program of the same PC may cause, it tries every 10 minutes.
The password is tied to its address: after changing the address, type it again.

Anybody can name a torrent. After reading the list, the assistant therefore opens nothing
before the next question, as with the news.

## Manual checklist

- [ ] Connect from the PC, then from the TV, with a user, then without one.
- [ ] A wrong password: said once, and qBittorrent's log shows one failure only.
- [ ] Hundreds of torrents: the arrows stay quick, and the focus never jumps.
- [ ] OK, OK pauses; OK, OK again resumes. Both with qBittorrent 4 and 5.
- [ ] Quit qBittorrent: the list stays, with the time of the last answer. Start it: it resumes.
- [ ] Restart the PC: the tile works without typing anything.
