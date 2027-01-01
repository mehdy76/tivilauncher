# Design

Read from 3 m, used for a few seconds, in the dark. Values live in
`frontend/src/themes`; this file explains the choices.

- **Tabs.** Discover and Apps, at the top centre of any layout, between the weather and
  the clock. The one shown is underlined; it is filled when it has the focus, and an arrow
  above tells when Up leads there.
- **Discover.** One page moved by the focus: a large picture for the best thing now, then
  rows of the same `Tile`. The row with the focus always stands at the same height, and
  says what OK does and what holding it opens. A service without anything is a name at
  the end, never an error in the middle. Over a video there is no large picture.
  Each row can be turned off. A row that only leads to a page says so: from here nothing is
  requested nor paused.
- **Columns.** Each source is a full-height field of its own colour. The focused
  one slides open like a door: size, position, brightness and the "OK" key cap
  all change, so the focus never depends on colour alone. Five at most show, or the
  names would be cut: the others wait behind an edge and a number on each side. The top
  is quiet, for no seam to cross the tabs and the clock.
- **Mosaic.** Tiles of 1 or 2 columns and lines on a grid of 400 × 266, 24 apart; the size
  says what matters most. Words over a picture are light in every theme, on a dark veil. The
  page slides by whole columns and the next one shows its edge.
- **Contents.** A list of names on the left never changes size; the right belongs to the
  chosen one, whose hue washes the page. One place has the focus, the other keeps a quiet mark.
- **Colour.** Deep and saturated when focused, close to black at rest. Every
  field comes from one hue per source; a theme sets lightness and chroma.
  White is kept for text and the key cap. Amber means something needs attention.
- **Themes.** Each has a character of its own in colour, corners, type and focus, all in
  variables that `velvet.css` documents: `oled` black and thin lines, `cinema` brass and
  serifs, `nordic` round and cold, `synthwave` square neon, `miami` dusk
  behind palm trees, `gothic` black with red lines and blood from the top, `console` charcoal and green, `daylight` light for the day,
  `contrast` a border around everything. A component never has a colour of its own:
  a veil is a share of `--ink`. The tests check the contrasts.
- **Focus.** A theme says how it shows: a frame by default; with `glass`, in the
  manner of Apple TV, the element grows over a shadow. It goes best with the shelf,
  where the focused source also lights the background.
- **Type.** Schibsted Grotesk, or fonts of Windows in the other themes: nothing else is
  shipped. At 1080p: names 148 px, messages 40, actions 38,
  reminders 30, alerts 28, which is the minimum. Only the chat over a stream may be smaller, 20 at
  first and down to 12: the user chooses.
- **Space.** 96 px at the sides and 54 px at the top, 5 % of a 1080p screen. All
  sizes are multiples of `--u`, one 1080p pixel, so 4K and Windows scaling
  change nothing.
- **Motion.** 240 ms, strong ease-out, `transform` and `opacity` only. It shows
  where the focus went. With reduced motion, changes are immediate.
- **Power menu.** A panel in the middle of the screen, over any layout and over the
  application, which goes on: 2 rows of up to 4 round buttons with their name below. The
  focused one is filled, the only bright area. It covers the small picture too.
  No reminder of the buttons: the grid is enough. Settings and Phone are larger
  panels of the same kind. Settings have their sections on the left and the lines of one
  on the right; themes are chosen among small screens drawn with themselves.
  Restart and shut down ask again, with "Annuler" focused. The sleep timer lists its
  delays the same way, and shows what is left under its name.
- **Options of an application.** Holding OK for half a second opens a door that
  slides in from the right. OK alone thus acts when released. An application being moved
  stands higher than the focus, with arrows towards where it can go.
- **Open applications.** What is in front receives the remote, and one application is
  heard. The list is a band at the bottom, over the video, dimmed but moving; it
  starts on the previous application. A small icon next to a logo tells what runs:
  playing, paused or in a corner. The home screen over a video keeps the names low, on
  a dark gradient, or high when a small picture is at the bottom. No blur.
- **Saying before doing.** What replaces a picture on a spoken order waits 3 seconds,
  with a bar; what disturbs nothing is done at once and can be taken back for 6.
- **Twitch.** A full screen that slides over any layout: 3 columns, 2 rows, moved
  by the focus and never scrolled freely. The focused channel has a frame and
  brighter text. OK plays a live channel, holding OK opens its page. Nothing covers
  a stream while it loads. While a stream is being added, the player goes on in the
  corner, a line under the tabs says what OK and Back do, and the picture changes
  side when the focus gets under it.
- **Twitch player.** The video fills the screen and the menus come only when asked:
  round buttons at the bottom, with the name of the focused one, a row of live
  channels, or a strip to adjust the chat. A short reminder of the keys shows when a
  stream starts. Above both, a live stream shows its name, its title on two lines at
  most, then "live", the category and the viewers. Up to four streams: small pictures, a column or a mosaic, where a
  frame marks the one heard while menus show. The chat is over the video, on an
  adjustable dark ground, or next to it. It hides over a stream that shows an
  advertisement.
- **Videos of the PC.** Nothing shows while a video plays. OK pauses and shows a line for the
  time and round buttons; left and right move at once, faster when held. Sound, subtitles and
  options are a panel on the right, over the picture, which goes on: a choice is seen and
  heard before the panel closes. Subtitles go above whatever is written at the bottom, and to
  the left while their panel is open. What comes next waits 8 seconds, with a bar, and Back
  stops it.
- **Previews.** The focused application shows a line of its content; what does not
  fit is left out, never shrunk. Every picture with text is a `Tile`.
- **Weather.** The home screen tells the time, the date and today's weather in one band at
  the top, which no layout covers; an alert takes the place of the details. The screen
  is one page: left and right choose the day, and all below follows. A coloured dot tells
  how bad UV and air are, always next to a number or a word.
- **News.** One large story and two beside it, then rows of three; the topics that
  have articles filter them, and the sources are at the end of that line. Without a
  picture, a card takes the colour of its topic and shows the summary. OK opens a page
  to read before the whole article; left and right go to the next story.
- **Downloads.** One list, which always has the focus: left and right filter it, OK opens a
  door with the details, where pausing comes first. Titles are made readable, the name of
  the file is in the details. What is in progress has a bar and a large percentage; what is
  finished is quiet. Amber only for what is stuck. The focus follows a download, not a line.
- **Browser.** Its screen is one line to type in, then the favourites, then the last pages,
  each with the picture of its site. Over a page, only a thick double ring shows where
  one is, readable on light and dark pages, and a small line with the address while it
  loads. The menu is a panel on the right, the page stays visible beside it.
- **Settings.** Three levels at most: eight menus with their present state, the options
  of one, the values of an option. The path is above the title, and a line at the
  bottom says what the focused option does, or why it cannot be used and what to do.
  Values are listed and applied by OK only, never gone through blindly; a switch is
  drawn as one; themes and layouts are pictures. The right of a line tells what OK
  does: an arrow opens, a switch turns, a button names its action. What cannot be
  taken back is asked, with "Annuler" focused.
- **Files, Videos, Photos.** One explorer: the same first screen, the same keys and the same
  panel, with what each is for. Cards for the drives, rows for a folder, one icon for each kind and no
  colour for it. What can be done is in the panel on the right, never on the row. Deleting
  asks, and asks again when there is no recycle bin. What does not show is counted, and the
  screen says where it is.
- **Photos.** A grid of five without names; a folder has a cover, its icon and its name. Then
  one photo on black. The date and the place show for a moment after a key, then leave.
- **Built-in screens.** All in `Screen`, with the same header and the same panel
  for a code, an error or a wait.
- **Typing.** A keyboard on the TV only for an address: 10 columns, no layers, and
  the two actions as wide keys below. A real keyboard also works.
- **Hints.** A button is written with its name on the remote ("OK", "Retour"), and
  `input/buttons.ts` alone knows what another device has instead. Always through
  `ActionHint`, or `Cap` in a `<kbd>`, or `Phrase` for a sentence. `Shoulder` puts LB and
  RB at the ends of tabs, and only a controller shows them. The drawings keep the colours
  of the key: a letter or a shape tells the button, never a colour, and there is no logo.
- **Windows on the PC.** Setup and configuration use the colours and the font of
  the TV, but normal pixels, a pointer and native controls. Changes are saved as
  they are made; what is refused is explained next to its field.
- **Measures.** "Stats for nerds" is a wide panel: pages on the left, graphs of two
  minutes that fill from the right. Each measure has its colour (`--metric-*`),
  always next to its name and number; a second line is dashed. Graphs move for a
  quarter of a second a second, so that looking costs little. Under the graph of
  the network and of the disk, a list of all of them: moving in it changes the
  graph; the one shown is in bold with a bar at its left.
- **OLED.** Dark grounds. After 5 idle minutes (1 to 30, in the settings) a screensaver
  covers the page, which is not drawn: by default the symbol, dim, drifting and coming
  back elsewhere. Every saver is almost all black, has nothing that stays in place,
  and turns fully black 30 minutes later. It never covers what plays, a dictation, an
  answer, an update or a code to sign in; with a small picture in a corner, the page
  only dims. The photos are the exception to "almost all black": offered only once a
  folder exists, darkened, and their help line says what they cost.
- **Brand.** Three doors, the middle one lit, form a T. `brand` holds the logo, the
  icons that the programs get and the patterns. The home screen shows it only while
  it loads, never longer.
