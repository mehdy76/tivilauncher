# The Twitch player

`tivilauncher-twitch` plays up to four live streams, or one video or clip, in the
official player.

| Press | On a live stream |
| --- | --- |
| OK, Down | The buttons |
| Up | The followed channels that are live |
| Left | The next stream; with one stream, the list |
| Right | The chat, shown or hidden |
| Back | Closes what is open, else the player |

On a video, Left and Right move 30 s and OK pauses.

While the player is open, OK on Twitch on the home screen goes back to it. Down on
Twitch opens the Twitch screens, to choose another channel or add one beside.

## How it works

- Each stream has its own window: Twitch pauses a player that anything of its own
  page covers. A transparent window above them draws the menus and the chat. A black
  window below has the keyboard.
- Moving a stream does not restart it, so it shows no new advertisement.
- No advertisement is blocked or skipped. When another channel is asked, the present
  one stays until the advertisement of the new one is over. The new one is muted. It
  is small with small pictures or a column, not in a mosaic. With four streams, or if
  the present one is not playing, the new one takes its place at once.
- An advertisement is recognised by a duration of 0 until the live begins. This was
  seen in tests, Twitch does not document it. Advertisements in the middle of a
  stream are not detected.
- The chat does not show over a stream that starts or shows an advertisement. The
  messages of the player, such as "arrives after the advertisement", are not checked
  against it.
- The chat is read over Twitch IRC without an account, under a `justinfan` name that
  Twitch does not document. The player cannot write in it.
- Twitch asks that embedded players be at least 400 x 300 and not obscured. The chat
  and the small pictures over a video do not respect the second point. They are your
  choice, at your own judgement. The chat can go next to the video instead.
- The settings of the player are in `%LOCALAPPDATA%\TiviLauncher\twitch-player.json`.
  The launcher tells who is live in `twitch-lives.json`, in the same folder.

## Development

`tivilauncher-twitch --windowed --channel <login>` shows a normal window, without
sound. With `npm --prefix frontend run dev`, the page
`/player.html?channel=domingo&chat=true&ad=6` simulates the player: `ad` is the length
of the advertisements in seconds. F9 changes channel, F8 adds one.

## Manual checklist

Automatic tests cannot check the real player, the remote or the TV.

| # | Do | Expected |
| --- | --- | --- |
| 1 | OK on a live channel | It plays at once, after the advertisement |
| 2 | OK held on a live channel | Its page: videos, clips, chat |
| 3 | In the player: OK, Back, Back | The buttons show, they close, the player closes |
| 4 | Up, choose a live channel, "Regarder" | The present one stays until the advertisement ends |
| 5 | Up, "Ajouter à côté", until four streams | Four streams, only the main one heard |
| 6 | "Disposition": small pictures, column, mosaic | No stream starts again |
| 7 | Left, then "Mettre en grand" in the list | The picture and the sound change stream |
| 8 | Right, then "Régler le chat" | The chat shows; position, size, text and background change |
| 9 | "Chat : à côté", then close the player and open it | Right shows the chat next to the video again: the settings are kept |
| 10 | "Son des publicités": normal, low, off | The advertisement follows |
| 11 | Home, Down on Twitch, the page of a channel: "Ajouter à côté" | It joins the player |
| 12 | Play a video, then a clip | Each plays; on the video, pause and move |
| 13 | Four streams on the TV for 15 minutes | All go on, none stutters or pauses |
| 14 | Hold Home, put the player in a corner, then full screen | The main stream alone in the corner, then all of them |
| 15 | Home over the player, then Back | The home screen over the video, then the player |
| 16 | After a list of the launcher, an advertisement, a new stream | The remote still works in the player |
