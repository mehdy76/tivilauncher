import type { GamesTexts } from "./fr";

const en: GamesTexts = {
  title: "Games",
  names: { snake: "Snake", pong: "Pong", bricks: "Brick breaker", blocks: "Blocks", numbers: "2048" },
  players: { snake: "1 to 4 players", pong: "1 to 4 players", bricks: "1 player", blocks: "1 player", numbers: "1 player" },
  how: {
    snake: "The arrows turn. Eat the dots, without touching a snake.",
    pong: "Up and down move the paddle. The first to 7 points wins.",
    bricks: "Left and right move the paddle. Break the whole wall.",
    blocks: "Left and right move, up turns, OK drops. Fill whole lines.",
    numbers: "The arrows slide the tiles. Two equal numbers add up.",
  },
  phone: {
    add: "Play with a phone",
    none: "Together, one phone each",
    help: "OK shows how to add a phone. Then touch “Games” on its remote.",
    ready: (n) => (n > 1 ? `${n} phones ready to play` : "1 phone ready to play"),
  },
  best: (n) => `Best: ${n}`,
  score: "Score",
  lives: "Lives",
  level: "Level",
  record: "Best",
  player: (n) => `Player ${n}`,
  team: (names) => `Team ${names}`,
  computer: "The TV",
  and: " and ",
  lobby: {
    title: "Who is playing?",
    text: "To play too, open “Games” on the remote of another phone.",
    alone: "Another phone can still join you.",
    start: "Start",
  },
  paused: { title: "Paused", resume: "Resume", leave: "Other games" },
  over: {
    title: "Game over",
    record: "New best score!",
    won: "You won!",
    lost: "The TV won",
    draw: "It is a draw",
    wins: (who) => `${who} wins!`,
    win: (names) => `Team ${names} wins!`,
    score: (n) => `Score: ${n}`,
    again: "Play again",
  },
};

export default en;
