# Steam

A tile that opens Steam in Big Picture. It shows only when Steam is installed: the
launcher looks for `steam.exe` when it starts, in its usual folder, then where Steam says
it is (`SteamExe` in `HKCU\Software\Valve\Steam`).

Settings > Home and applications > Applications shows or hides it, like the others. The
name, the colour, the program and its arguments are in `tivilauncher-config`.

When Steam exits, or only Big Picture, the home screen comes back, even if another
application was left open. A tile that the user had already left disturbs nothing.

## How it works

`internal/apps/steam_windows.go` holds what is not like the other applications:

- `steamwebhelper.exe` draws the windows. Big Picture is the one with this name in its
  title, or else the one that fills the screen: the title is translated.
- Steam gets 3 minutes to show it, since it may update itself first. A window to sign in
  comes to the front meanwhile.
- While a game runs (`RunningAppID` in the registry), Steam counts as open even if Big
  Picture has no window.
- The game is what "Steam" means then: going back to it, or its live picture in the list,
  is about the window of the game, which keeps its size. Only Big Picture goes to a corner; the
  game waits behind, silent, and is not paused.
- A game is a program started by Steam, or in a folder `steamapps\common`: some publishers put
  a program between the two, which ends before the game.
- Big Picture is marked (a window property) once it is found: in a corner it no longer fills the
  screen, and some languages have no "Big Picture" in its title (Turkish, Finnish, Chinese...).
- A small picture over Steam is put back above every 2 seconds if something covers it: games
  in exclusive full screen go above everything. One that does not go through the compositor of
  Windows may still hide it.
- Closing it from the launcher runs `steam.exe -shutdown`, and ends it by force after
  20 seconds.
- Unlike the others, it does not end with the launcher: a game or a download may run.

## Checklist

| # | Do | Expect |
| --- | --- | --- |
| 1 | Start the launcher without Steam, then with it | No tile; the tile |
| 2 | OK on the tile, Steam closed, then again with Steam already in the background | Big Picture, both times |
| 3 | The same, signed out of Steam | The window to sign in, in front |
| 4 | In Big Picture: Power > Exit Steam | The home screen |
| 5 | In Big Picture: Power > Exit Big Picture | The home screen, not the window of Steam |
| 6 | Start a game, play a few minutes, quit it | Nothing covers the game; back in Big Picture |
| 7 | Home during a game, then OK on the tile | The home screen, then Steam |
| 8 | Leave a film paused in Jellyfin, open Steam, exit it | The home screen, not Jellyfin |
| 9 | Close Steam from the list of open applications | It exits by itself, without an error in the log |
| 10 | Put Steam in a corner, then in full screen | It follows |
| 11 | Hide Steam in the settings | The tile goes, and stays away after a restart |
| 12 | A video in a corner, open Steam, move in Big Picture for a minute | The picture stays small, above, silent |
| 13 | The same, then start a game, in a window without borders, then in full screen | The picture is above the game, after 4 seconds at most; the game stays in front |
| 14 | During a game: Home, then Back; hold Home, then OK on Steam | The game again, not Big Picture; the live picture is the game |
| 15 | During a game, put Steam in a corner over YouTube, then full screen | Big Picture in the corner, the game silent; then the game, at its size |
| 16 | Steam in a corner on a screen of 1920 x 1080 | The whole of Big Picture, not a part of it |
