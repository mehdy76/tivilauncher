# News

`internal/news` reads the chosen RSS 2.0, RSS 1.0 and Atom feeds about every 15
minutes, when there is a network. The last articles are kept in
`%LOCALAPPDATA%\TiviLauncher\news.json`, to show at once at the next start.

The built-in list is `internal/news/catalogue.go`. In `launcher.json`, `news.sources`
holds the identifiers chosen among it (absent: those by default) and `news.feeds`
those that the user added.

## Feeds are not trusted

- Texts are reduced to plain text. Only `http` and `https` addresses are kept.
- A redirect, or a feed that a page announces, cannot lead to this PC or to the home
  network: the address is checked after the name is resolved. A feed of the home
  network that the user typed is allowed (`"local": true`).
- Pictures and articles with an address of the home network are dropped. A public name
  that resolves to a private address is not detected for those two, which the launcher
  never fetches itself.
- Bodies are cut at 4 MB, feeds at 40 items, requests at 15 s and 5 redirects.

## Manual checklist

- [ ] "Actualités" opens with articles; pictures load.
- [ ] Up from the first story reaches the topics; left and right filter at once.
- [ ] OK on a story opens its page; left and right change story; OK opens the article
      in the browser; Back returns to the same story.
- [ ] "Sources": switch one off, its articles leave. Switch all off: the screen says so.
- [ ] Add `numerama.com` with the remote: it appears in "Mes sources". Remove it.
- [ ] Add `example.com`: "no feed" is said. Add the same source twice.
- [ ] Settings > Actualités et navigateur > Sources d'actualités, then Back, returns to the settings.
- [ ] Cut the network: the old articles stay, with a note. Restore it: they refresh.
- [ ] Restart the launcher without network: the last articles show.
