import type { Direction } from "../../layouts";
import type { Press } from "../../screens/entry.svelte";
import type { PhonePlay, Snapshot } from "../../types";
import type { ModuleContext, ModulePage } from "../module";
import { buildMenu, buildPlay, columns, kinds, toldBy, type Told } from "./games";
import type { Button, Game } from "./play/game";
import type { GameId, Phase, ShownGame } from "./types";

/** At the end, for a button pressed in the heat of the game not to start another. */
export const calm = 800;
/** After a picture that took too long, the game only goes this much further. */
const longest = 50;

const arrows: Record<string, Button> = { ArrowUp: "up", ArrowDown: "down", ArrowLeft: "left", ArrowRight: "right", Enter: "ok" };
const keys: Record<string, string> = { up: "ArrowUp", down: "ArrowDown", left: "ArrowLeft", right: "ArrowRight", ok: "Enter", back: "Escape" };

/** The choice of a game, then the game. The remote of the TV has the first place, which it shares with the first phone. */
export class GamesPage implements ModulePage {
  private focused = $state(0);
  private chosen = $state.raw(kinds[0]!);
  phase = $state<Phase>("menu");
  /** Draws itself: the page only follows what it tells. */
  game = $state.raw<Game>();
  private told = $state.raw<Told>();
  /** The phones that are there. */
  private phones = $state.raw<number[]>([]);
  /** Those of this game, by place. */
  private seats = $state.raw<number[]>([]);
  private best = $state(0);
  private record = $state(false);
  private ended = 0;
  /** To start as soon as the screen opens. */
  private wanted: GameId | undefined;

  constructor(private readonly context: ModuleContext) {}

  get open(): boolean {
    return this.context.snapshot().screen === "games";
  }

  /** Nothing is over it. */
  private get front(): boolean {
    const { menu, stage, voice } = this.context.snapshot();
    return this.open && stage.layer === "" && !menu.open && !voice.status;
  }

  get playing(): boolean {
    return this.phase === "playing";
  }

  get ok(): string {
    return this.context.t().ok;
  }

  get back(): string {
    return this.context.t().back;
  }

  get menu() {
    const { snapshot, t } = this.context;
    return buildMenu(snapshot(), this.focused, this.phones.length, t());
  }

  get table() {
    const { chosen, phase, told, best, record } = this;
    if (phase === "menu") return undefined;
    return buildPlay({ id: chosen.id, phase, seats: this.count, told, best, record }, this.context.t());
  }

  /** How many play. The remote plays for the first when there is no phone. */
  private get count(): number {
    const { phase, chosen } = this;
    return chosen.max === 1 ? 1 : Math.max(1, (phase === "lobby" ? this.phones : this.seats).length);
  }

  /** For the phones, or null while something else shows. */
  get shown(): ShownGame | null {
    if (!this.open) return null;
    const { phase, chosen, told, best, record } = this;
    const waiting = phase === "menu" || phase === "lobby";
    return {
      id: phase === "menu" ? "" : chosen.id, phase, seats: waiting ? this.phones : this.seats, max: chosen.max,
      scores: waiting ? [] : (told?.scores ?? []), best: waiting ? 0 : best, record, winners: waiting ? [] : (told?.winners ?? []),
    };
  }

  tell(): void {
    void this.context.backend.shownGame(this.shown);
  }

  opened(next: Snapshot): void {
    const { wanted } = this;
    this.wanted = undefined;
    if (wanted) this.choose(wanted, next);
    else if (this.phase === "playing") this.phase = "paused";
    else if (this.phase !== "paused") this.phase = "menu";
  }

  show(id: string): void {
    this.wanted = kinds.find((kind) => kind.id === id)?.id;
  }

  asked(number: number): void {
    const id = kinds[number - 1]?.id;
    if (this.open) id && this.choose(id);
    else this.wanted = id;
  }

  press(event: Press, direction?: Direction): void {
    const { key, repeat } = event;
    if (this.phase === "menu") return this.onmenu(event, direction);
    if (repeat) return; // games hold their buttons themselves
    if (key === "Escape") {
      if (this.phase === "playing") this.phase = "paused";
      else this.leave();
    } else if (this.phase === "playing") {
      const button = arrows[key];
      if (button) this.game?.press(0, button);
    } else if (key === "Enter") this.go();
  }

  release(key: string): void {
    const button = arrows[key];
    if (button) this.game?.release(0, button);
  }

  phonePlay({ player, do: what, what: name, players }: PhonePlay): void {
    this.phones = players;
    // A game for one is for whoever holds a phone.
    const seat = this.chosen.max === 1 ? 0 : this.seats.indexOf(player);
    if (what === "choose") {
      if (this.open) this.choose(name as GameId);
      else this.show(name);
    } else if (what === "leave") {
      if (seat >= 0) this.game?.leave(seat);
      // Nobody is left to hold it.
      if (this.phase === "playing" && this.seats.length > 0 && !this.seats.some((one) => players.includes(one))) this.phase = "paused";
    } else if (what === "up") {
      if (seat >= 0) this.game?.release(seat, name as Button);
    } else if (what === "down" && this.front) {
      const key = keys[name];
      if (this.phase === "playing" && name !== "back") {
        if (seat >= 0) this.game?.press(seat, name as Button);
      } else if (key) this.press({ key, repeat: false }, name === "ok" || name === "back" ? undefined : (name as Direction));
    }
  }

  point(index: number): void {
    if (this.phase === "menu") this.focused = Math.max(0, Math.min(kinds.length, index));
  }

  private onmenu({ key, repeat }: Press, direction?: Direction): void {
    const { backend } = this.context;
    const { focused } = this;
    if (direction) {
      const column = focused % columns;
      if (direction === "left" && column > 0) this.focused--;
      else if (direction === "right" && column < columns - 1) this.focused++;
      else if (direction === "up" && focused >= columns) this.focused -= columns;
      else if (direction === "down" && focused < columns) this.focused += columns;
    } else if (repeat) return;
    else if (key === "Escape") void backend.closeScreen();
    else if (kinds[focused]) this.choose(kinds[focused].id);
    else void backend.show("phone");
  }

  private choose(id: GameId, snapshot = this.context.snapshot()): void {
    const at = kinds.findIndex((kind) => kind.id === id);
    if (at < 0) return;
    this.focused = at;
    this.chosen = kinds[at]!;
    this.best = snapshot.games.best[id] ?? 0;
    this.game = this.told = undefined;
    // With phones, others may want to play too.
    if (this.chosen.max > 1 && this.phones.length > 0) this.phase = "lobby";
    else this.start();
  }

  private start(): void {
    const { max, make } = this.chosen;
    this.seats = this.phones;
    this.best = Math.max(this.best, this.context.snapshot().games.best[this.chosen.id] ?? 0);
    this.record = false;
    const game = new make(max === 1 ? 1 : Math.max(1, this.seats.length));
    this.game = game;
    this.told = toldBy(game);
    this.phase = "playing";
  }

  /** OK, out of the game. */
  private go(): void {
    if (this.phase === "paused") this.phase = "playing";
    else if (this.phase === "lobby" || Date.now() - this.ended >= calm) this.start();
  }

  private leave(): void {
    this.phase = "menu";
    this.game = this.told = undefined;
  }

  /** Time goes by, as long as the game can be seen. */
  step(ms: number): void {
    const { game } = this;
    if (!game || this.phase !== "playing") return;
    if (!this.front) {
      this.phase = "paused";
      return;
    }
    game.step(Math.min(ms, longest));
    const told = toldBy(game);
    if (JSON.stringify(told) !== JSON.stringify(this.told)) this.told = told;
    if (game.over) this.end(told);
  }

  private end({ scores }: Told): void {
    this.phase = "over";
    this.ended = Date.now();
    const { id, scored } = this.chosen;
    const score = scores[0]?.value ?? 0;
    if (!scored || this.count > 1 || score <= this.best) return;
    this.record = true;
    this.best = score;
    // At worst, it is forgotten.
    void this.context.backend.callModule("games", "score", { game: id, score }).catch(() => {});
  }
}
