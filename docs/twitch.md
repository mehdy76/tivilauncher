# The Twitch player

`tivilauncher-twitch` plays up to four live streams, or one video or clip, in the
official player.

| Press | On a live stream |
| --- | --- |
| OK, Down | The buttons |
| Up | The followed channels that are live; Up again, all the channels, while what plays goes on in the corner |
| Left | The next stream; with one stream, the list |
| Right | The chat, shown or hidden |
| Back | Closes what is open, else goes to the Twitch screens, while the stream goes on in the corner |

On a video, Left and Right move 30 s and OK pauses. Up does the same as on a live
stream, twice too.

With a controller, X pauses, ☰ shows the buttons, LB and RB go from one stream to the
next, and LT and RT move a video by 2 min. The hints follow the device in use, as in the
rest of the launcher: `keys.go` tells the page whether the keys are those of a keyboard.

When a live stream starts, a ring shows for 6 s what the arrows do. It goes beside the other
streams and the chat, never over them, unless they leave no room.

With the buttons, and when a live stream starts, its title, category and viewers
show, followed or not. They are at most about a minute old.

The same ring shows above the buttons, with what the arrows do there.

"Multistream" shows the streams that play, and how they share the screen: full screen, small
pictures (OK again moves them to the next corner), a column or a mosaic. OK on a stream
brings it to the front, Down then OK closes it, and the last tile adds one. In full
screen, the others go on behind, without sound.

"Suivre ou s'abonner" shows a QR code of the page of the channel, where a phone has both
buttons: Twitch lets no other application do either.

While the player is open, OK on Twitch on the home screen goes back to it. Down on
Twitch opens the Twitch screens, to choose another channel or add one beside.

"Ajouter un direct", in the same panel, opens these screens too, on all the channels. The player goes on
in the corner meanwhile. OK adds the channel beside, OK held opens its page, and Back
from the tabs returns to the player without a change.

Back on a live stream opens them as well, where the user left them. OK then watches the
channel instead, or fills the screen again with the one that plays. Back again closes
the stream; Up from the tabs, or Home, leaves it in the corner. Back on a video, a clip or
a stream that is over closes the player at once.

Up, twice, opens them whatever plays. Nothing can go next to a video, a clip or four
streams: OK then plays the channel instead, in the place of the main stream if there are
four. The line under the tabs says which of the two OK does.

## How it works

- Behind another application, the player pauses its streams itself (`rest`, `wake`), and tries
  again if one does not start. One paused by the user stays paused.
- A stream shown alone from the list of the launcher does not change the layout that the user
  chose. Choosing a stream that ended or was blocked starts it again.
- Each stream has its own window: Twitch pauses a player that anything of its own
  page covers. A transparent window above them draws the menus and the chat. A black
  window below has the keyboard.
- Moving a stream does not restart it, so it shows no new advertisement.
- No advertisement is blocked or skipped. When another channel is asked, the present
  one stays until the advertisement of the new one is over. The new one is muted. It
  is small with small pictures or a column, not in a mosaic. With four streams, or if
  the present one is not playing, the new one takes its place at once.
- An advertisement is recognised by a duration of 0, before a live stream or in the
  middle of it, where the duration is infinite otherwise. This was seen in tests,
  Twitch does not document it.
- When one interrupts the main stream, its sound goes down as "Son des publicités" says,
  and a panel offers to change stream, with this one in the corner, to change the sound,
  or to go on. It closes with the advertisement or with Back, and after 15 s when no other
  stream plays. With others, it first offers the next one, for as long as the advertisement
  lasts.
- When the advertisement is over, a message says so. If the user went to another stream
  meanwhile, a panel offers to return, for 15 s.
- A stream hidden behind the main one has a window as large, right below it. It only goes
  there once it has played: its first advertisement shows in the corner.
- Before some channels, Twitch asks to confirm that the content, for certain
  audiences, is wanted. The player accepts for the user, before the advertisement or
  after it. The page of Twitch is out of reach of ours, so Windows finds the button by
  its name, in French or in English (`confirm_windows.go`), when the player says that
  it is "Idle". If Twitch renames it, "La lecture n'a pas démarré" shows after about
  10 s. A channel that asks to sign in or to prove an age does not play.
- While the page of Twitch waits for a button, a click of the mouse on a stream goes to that
  page, at the same place, whatever the button is called. The buttons and messages of the
  player keep their own clicks, and a click shows the buttons again once the stream plays.
- The cache of the pages is limited to 256 MB (`cache.go`). Chromium sets no such limit to the
  code it compiles: when the player starts, a cache above 512 MB is deleted, and is made again
  while the stream starts. The sign-in and the choices are not in it.
- The player asks the launcher for its Twitch screens through an event of Windows, as
  it has no other link to it. Without a launcher, "Ajouter un direct" and Up only offer
  the followed channels.
- The chat does not show over a stream that starts or shows an advertisement. The
  messages of the player, such as "arrives after the advertisement", are not checked
  against it.
- The chat is read over Twitch IRC without an account, under a `justinfan` name that
  Twitch does not document. The player cannot write in it.
- Twitch asks that embedded players be at least 400 x 300 and not obscured. The chat
  and the small pictures over a video do not respect the second point. They are your
  choice, at your own judgement. The chat can go next to the video instead.
- "Qualité" goes through what Twitch has for the channel, for the main stream; the small
  ones stay automatic. It is kept as a number of lines: a channel without it gets the
  nearest one below. Seen in tests: Twitch keeps to it, in a small window too.
- The settings of the player are in `%LOCALAPPDATA%\TiviLauncher\twitch-player.json`.
  The launcher tells who is live in `twitch-lives.json`, in the same folder.
- The player says which channels are on its screen in `twitch-playing.json`, and the
  launcher asks Twitch about those that are not followed, then answers in
  `twitch-others.json`. These are not offered among the other live channels. The first
  file also tells the launcher whether a channel can go next to what plays, and which streams
  to list among the open applications, the main one first. An event of Windows says that it
  changed. The launcher answers with `--channel <login> --do full`, `close` or `manage`.

## Development

`tivilauncher-twitch --windowed --channel <login>` shows a normal window, without
sound. With `npm --prefix frontend run dev`, the page
`/player.html?channel=domingo&chat=true&ad=6` simulates the player: `ad` is the length
of the advertisements in seconds. F9 changes channel, F8 adds one. The channels
`voisin` and `discret` are not followed.

## Manual checklist

Automatic tests cannot check the real player, the remote or the TV.

| # | Do | Expected |
| --- | --- | --- |
| 1 | OK on a live channel | It plays at once, after the advertisement |
| 2 | OK held on a live channel | Its page: videos, clips, chat |
| 3 | On a live stream: OK, Back, Back, Back | The buttons show, they close, the stream goes on in the corner over the list, it closes |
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
| 17 | A channel for certain audiences | It plays without a question, after the advertisement |
| 18 | "Ajouter un direct", then OK on a channel | The player goes on in the corner; the channel joins it, full screen |
| 19 | "Ajouter un direct", then Back | The player again, with nothing changed |
| 20 | Play a channel that is not followed, then Down | Its title, category and viewers show within a few seconds; "Autres directs" does not list it once closed |
| 21 | On a live channel: Up, Up, then OK on a channel | The followed channels, then the Twitch screens with the player in the corner, heard; the channel joins it |
| 22 | The same on a video, on a clip, and with four streams | The line says "Regarder à la place"; the channel replaces the video or the main stream |
| 23 | Hold Up over the video | It stops at the followed channels |
| 24 | Wait for an advertisement in the middle of a stream | The sound goes down and "Pause publicitaire" shows; OK opens the channels, with the player in the corner |
| 25 | A channel where a button of Twitch stays on the screen: click on it with the mouse | Twitch gets the click; once it plays, a click shows the buttons of the player |
