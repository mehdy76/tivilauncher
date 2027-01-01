# The browser

`tivilauncher-browser` shows web sites, with the 11 buttons of the remote.

| Press | On a page |
| --- | --- |
| Arrows | The next link, button or field that way; the page scrolls when there is none |
| OK | Opens it; on a field, the keyboard; on a video, plays or pauses |
| OK held | The menu |
| Back | Leaves the full screen, else the page before, else closes the browser |
| Left, Right | On a video in full screen, 10 s back or on |

A controller has more: ☰ or Y opens the menu, LB and RB go to the page before and after,
LT and RT move by a page, and the right stick scrolls. LB never closes the browser.

With "Pointeur", the arrows move a pointer that speeds up, and the edges scroll. It is
for sites where the focus is not enough, and it is kept for each site, like the zoom and
the choice about advertisements. A keyboard types directly in the fields.

The screen of the browser, on the home screen, has the address or search line, the
favourites and the last pages. OK held on one pins it, renames it or removes it. A
pinned site is an application like the others: it moves, hides and opens with OK. All
sites share one browser.

## TikTok and Instagram Reels

Both have a tile. On the page of a feed, Up and Down go to the previous and next video, OK
pauses, Right leads to the like button then to what is around, Left to the menu of the site,
and Back returns to the video. The sound comes on by itself. A window of the site, such as its
sign-in, takes the remote as on any page. `frontend/src/browser/page/feed.ts` knows the two
sites. Hiding a tile keeps it hidden.

- [ ] TikTok, signed in: Down goes to the next video. Signed out, its sign-in window locks the page.

## How it works

- The page is a WebView2 made by `internal/webview`, without Wails: nothing in it can
  speak to Go. Its menus are a transparent window above, served by our own handler.
- `frontend/src/browser/page` is the script that finds the focus. It is built into
  `page.js` and runs in an isolated world, where the page can neither see nor change it.
  What it answers is still not trusted: it only says where to click.
- Clicks and keys are real ones, sent through the debugging protocol of the browser,
  inside the program: no port is open.
- Frames of the same site and shadow roots are walked through. The focus also enters
  frames of other sites, such as those that ask about cookies.
- Only `http` and `https` open. Links to a new window open in place. Downloads,
  permissions, the menu and the tools of the browser are refused. This PC
  (`localhost`) is out of reach of pages.
- A site with a wrong certificate does not open, and there is no way round it.
- `internal/blocker` compares names with a list written for this project
  (`internal/blocker/hosts.txt`), about 270 servers. Nothing is downloaded. It
  recognises the usual ones, less than a large list would. The advertisements that a site
  serves by itself stay. Add a line to block one more.
- The browser writes `browser-pages.json` (last pages, zoom, orders) and the launcher
  alone writes `browser.json` (favourites), both in `%LOCALAPPDATA%\TiviLauncher`. A
  Windows event tells the other one.

- Banners about cookies are the work of DuckDuckGo's autoconsent, an extension of Chromium
  that refuses them where it can. Its files, unchanged, and its licence (MPL 2.0) are in
  `internal/cookies`; `build.ps1`, the installer and the updater put them in
  `extensions\cookies`, beside the programs. Without them, nothing is hidden and the
  setting does not show. Only this folder is read, never one of the user's data:
  an extension sees all that pages show. It is loaded each time the browser opens, others
  are removed, and pages open without it when it fails. "Bandeaux de cookies" in the
  settings turns it off, from the next time the browser opens.

Known limits: a site may refuse to play protected video, or ask to prove that one is not
a robot. Windows does not tell which of our programs plays: pausing may touch both
Twitch and the browser. Some sites only offer to accept cookies or to pay: the browser
does not choose.

## Development

`tivilauncher-browser --windowed --mute --url https://fr.wikipedia.org` shows a normal
window, without sound. `--extension <folder>` tries an extension, with `--windowed` only;
`testdata/extension` is one that marks pages and tells what WebView2 lets it do. `--local` lets pages of this PC open, with `--windowed` only.
With `npm --prefix frontend run dev`, `/browser.html?show=menu` shows the menus alone.

## Manual checklist

| # | Do | Expected |
| --- | --- | --- |
| 1 | Browser, OK on the line, type `arte.tv` | The site opens |
| 2 | Arrows on a long page | The focus is always visible, below fixed headers |
| 3 | A search, a result, Back, Back | The page before each time, then the browser closes |
| 4 | OK held, add to favourites, pin | Both show on the TV, with the picture of the site |
| 5 | OK held, pointer, hold an arrow | The pointer speeds up, the edges scroll, OK clicks |
| 6 | A video: OK, full screen, Left, Right, Back | It plays, moves, leaves the full screen |
| 7 | OK held, "Lire l'article" on a news page | The text alone, large |
| 8 | Unplug the network, reload | A clear message; OK tries again |
| 9 | `https://expired.badssl.com` | Refused, without a way round |
| 10 | Home, hold Home, corner | As with other applications |
| 11 | A game controller | Same moves; A is OK, B is Back, Y the menu, LB and RB the pages before and after, LT, RT and the right stick scroll |
| 12 | OK on a headline in News and in Discover | The article opens |
| 13 | With `extensions\cookies`, a site that asks about cookies, then again with the setting on "Affichés" | No banner, then the banner |
