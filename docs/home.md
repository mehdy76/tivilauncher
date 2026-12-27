# The home screen: Discover and Apps

Two tabs at the top. **Discover** shows first when the launcher starts: what to watch
now, all services together. **Apps** is the layout chosen in the settings.

| Press | In Discover | In Apps | On the tabs |
| --- | --- | --- | --- |
| Up | The row above, then the tabs | The tabs | |
| Down | The row below | The screen of the service | Enters the tab |
| Left, Right | In the row; Right past its end: Apps | As before; Left of the first application: Discover | Switches tab |
| OK | Plays, or opens the article | Opens the application | Enters the tab |
| Hold OK | The screen of the service | The options of the application | |
| Back | The top of the page | | Enters the tab |
| Home | Apps | Discover, at the top | The other tab |

These are the arrows of Columns and Shelf. The two other layouts have their own Discover:

- **Mosaic**: tiles of several sizes, one of each service in turn, the best thing first. The
  arrows go to the closest tile; Right past the end of Discover: Apps. In Apps, holding OK
  offers "See all", for the screen of the service. Over a video or with an application in a
  corner, a single line of tiles leaves room for it.
- **Contents**: a list on the left, of the rows or of the applications, and the content of
  the chosen one on the right. In Discover, Right or OK goes into the content, Left or Back
  returns to the list. In Apps, Right opens the screen of the service.

Down on YouTube, Jellyfin, Twitch or the browser scrolls down to its screen. Up from the
top of that screen, its tabs included, scrolls back to its application, wherever it was
opened from. Holding Up stops at the top first.

A change of tab slides the two pages. Holding Left or Right stops at the edge first. Apps
is entered on its first application, and Discover where its focus was left.

Over a video, Back returns to it. A tab and its focus stay as they were while an
application, a screen or a menu shows.

## How it works

- `frontend/src/screens/discover.ts` turns the snapshot into rows and moves the focus:
  plain functions. The focus is the identifier of an entry, so new data never moves it.
  Until it is moved, it stays on the best thing: a film to resume, then who is live, then
  a new video.
- `frontend/src/home.svelte.ts` holds the tab and the focus. `Discover.svelte` only draws
  the rows and the pictures near the screen.
- A layout may have its own Discover (`discover` in `frontend/src/layouts/index.ts`): it
  arranges the same rows, says where the arrows lead and draws them. When there is only a
  message to show, it is always that of `Discover.svelte`.
- A service that is signed out or silent hides nothing else: it gets one entry in a last
  row, unless its application is hidden. One that was only cut off keeps its last rows.
- The rows of the modules come from the modules themselves (`discover` in
  `frontend/src/modules/module.ts`): the downloads of qBittorrent, and the films and series
  of Seerr that nobody has nor asked for, read again every 6 hours. OK on one of these opens
  its page: nothing is requested from Discover.
- Jellyfin suggestions come from the server (`/Movies/Recommendations` and
  `/Items/Suggestions`), without what was watched, and change every 3 hours.
- YouTube gives its recommendations to no program. `internal/youtube/suggest.go` ranks the
  popular videos of the country of Windows, and those of the subscriptions that found no
  room; its comment gives the points. It costs about 36 of the 7,000 units spent a day, and
  no search. The last 30 videos started are kept in
  `%LOCALAPPDATA%\TiviLauncher\youtube.launched`, encrypted, and erased when signing out.

To see it without an account: `npm run dev` in `frontend`, then for example
`?jellyfin=0,0`, `?subscriptions=signed-out`, `?twitch=empty`, `?news=empty`,
`?layer=home`, `?corner=twitch&place=top-left`.

## Settings

Home and applications > Content of Discover turns each row on or off. `launcher.json` keeps
those that are off, in `ui.discoverOff`, so that the rows of a later version show. A row that
is off does not feed the large picture either.

The lines are in `settingsOf` (`screens/build.ts`), and `screens/sections.ts` says in
which section each one shows. One that is not listed there shows in the last section.

## Checklist

| # | Do | Expect |
| --- | --- | --- |
| 1 | Start the launcher | Discover, with the large picture and the first row |
| 2 | Up, Right, Down | The tabs, then Apps slides in, then the focus on an application |
| 2b | Left on the first application, then Right until the end of a row, and once more | Discover slides in, then Apps again |
| 3 | Down several times, OK on a video, then Home | It plays; back on the same video |
| 4 | Home again, after a second, several times | The applications, then the top of Discover, and so on |
| 5 | Home over a video | The video shows behind the large title, not behind the rows |
| 6 | Hold OK on a stream | The Twitch screen |
| 7 | OK on a headline | The article in the browser |
| 8 | Sign out of YouTube | Its rows go; "Connecter YouTube" at the end of the page |
| 9 | A video in each corner in turn | It covers neither the tabs nor the clock |
| 10 | Settings > Apparence > Thème, try each | The whole screen changes at once; every text is readable |
| 11 | Leave the TV asleep a night, then wake it | The rows are those of the morning within a minute |
| 12 | Walk down and up all the rows on the mini PC | It stays smooth |
| 13 | Apps with more than five applications, in each layout, then move one across | The others wait behind an edge with a number, or run past the side; no built-in name is cut |
| 14 | Settings > Home and applications > Content of Discover, turn off the lives, then the large picture | They leave Discover, and no live shows at the top; kept after a restart |
| 15 | Turn everything off | Discover says so, and where to turn rows on; the tabs still answer |
| 16 | OK on a download, then on a film of Seerr | The details of that download; the page of that film, with nothing requested |
| 17 | Mosaic: go through Discover and Apps with each arrow, then hold OK on YouTube | Every tile can be reached; "See all" opens the screen of YouTube |
| 18 | Contents: Right on a row of Discover, Down, then Left; the same with Right on an application | Into the content and back to the list; the screen of the application |
