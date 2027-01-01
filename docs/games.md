# Games

The tile "Jeux" opens five small games. "Joue au serpent" or "lance Pong" starts one aloud.

| Game | Players | Keys |
| --- | --- | --- |
| Snake | 1 to 4 | The arrows turn. An edge leads to the other side, only a snake kills. |
| Pong | 1 to 4 | Up and down. The TV plays a side that has nobody, 7 points win. |
| Brick breaker | 1 | Left and right. Three lives, each level is faster. |
| Blocks | 1 | Left and right move, up turns, down goes faster, OK drops. |
| 2048 | 1 | The arrows slide the tiles. |

Back pauses, and Back again leaves. A game also pauses when something comes over it, or when its
last phone leaves. The best scores stay on the PC, but for those of games with several players.

## With phones

On the [remote of the phone](phone.md), the gamepad at the top opens the list of the games. When the
TV shows them, a line by the thumb leads there too. A game that is chosen opens on the TV.

Each phone is a player, with a colour and a number. Snake and Pong wait for OK before they start,
for others to join; a phone that comes later plays the next game. The remote of the TV plays for
the first player.

## How it works

The page plays: `frontend/src/modules/games/play` holds the games, which know neither the page nor
the phones. `internal/games` only keeps the best scores.

A phone opens the WebSocket `GET /play`, for paired phones only, and takes the first free seat. It
sends `{"do":"down","what":"left"}`, `up` for the release, or `{"do":"choose","what":"snake"}`, and
nothing else is accepted. It receives its number and what the TV shows. When the connection drops,
its buttons are released.
