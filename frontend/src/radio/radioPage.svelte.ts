import type { Backend } from "../backend";
import type { Direction } from "../layouts";
import { moveInGrid } from "../layouts/grid";
import type { Press } from "../screens/entry.svelte";
import type { Snapshot } from "../types";
import { outlet } from "./outlet";
import { Player, type Status } from "./player";
import { buildRadio, columns, playingStation, radioLine } from "./radio";
import { radioTextsFor } from "./radio.texts";

/** The screen of the radio, and what plays it: it goes on when the screen is left. */
export class RadioPage {
  private status = $state<Status>("");
  /** The station that has the focus: the list is sorted again with the favourites. */
  private focus = $state("");
  private readonly player: Player;

  constructor(private readonly context: { backend: Backend; snapshot: () => Snapshot }, create = outlet) {
    this.player = new Player((status) => (this.status = status), () => void context.backend.stopRadio(), create);
  }

  follow(snapshot: Snapshot): void {
    const held = snapshot.voice.status !== "" || Boolean(snapshot.reading);
    this.player.follow(playingStation(snapshot), held, snapshot.online);
  }

  stop(): void {
    this.player.stop();
  }

  /** The screen opens on what plays, or played last. */
  opened(): void {
    const { playing, last } = this.context.snapshot().radio;
    this.focus = playing || last;
  }

  view() {
    const snapshot = this.context.snapshot();
    return buildRadio(snapshot, this.status, this.focus, radioTextsFor(snapshot.ui.language));
  }

  line(): string {
    const snapshot = this.context.snapshot();
    return radioLine(snapshot, this.status, radioTextsFor(snapshot.ui.language));
  }

  press(event: Press, direction: Direction | undefined, hold: (tap: () => void, long: () => void) => void): void {
    const { backend, snapshot } = this.context;
    const { stations } = snapshot().radio;
    const { focused } = this.view();
    if (direction) {
      this.focus = stations[moveInGrid(focused, stations.length, columns, direction)]?.id ?? "";
    } else if (event.repeat) {
      return;
    } else if (event.key === "Escape") {
      void backend.closeScreen();
    } else {
      const station = stations[focused];
      if (!station) return;
      this.focus = station.id;
      // The playing one is named by the backend: OK again stops it.
      hold(() => void (snapshot().radio.playing === station.id ? backend.stopRadio() : backend.playRadio(station.id)), () => this.options());
    }
  }

  /** Holding OK. */
  options(): void {
    const station = this.context.snapshot().radio.stations[this.view().focused];
    if (!station) return;
    this.focus = station.id;
    void this.context.backend.setRadioFavourite(station.id, !station.favourite);
  }

  point(index: number): void {
    this.focus = this.context.snapshot().radio.stations[index]?.id ?? "";
  }
}
