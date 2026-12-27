import type { Direction } from "../../layouts";
import { moveInRow } from "../../layouts/grid";
import { Entry, type Press } from "../../screens/entry.svelte";
import type { Snapshot } from "../../types";
import type { ModuleContext, ModulePage } from "../module";
import type { Place } from "./types";
import { buildCity, buildPlaces, buildWeather, type CityState } from "./weather";

/** The forecast, and the choice of its town. */
export class WeatherPage implements ModulePage {
  private day = $state(0);
  /** That of the forecast once it shows. */
  private spoken = 0;
  private state = $state<CityState>("");
  private places = $state.raw<Place[]>([]);
  private place = $state(0);

  readonly view = $derived.by(() => buildWeather(this.context.snapshot(), this.context.now(), this.context.t(), this.day));
  readonly towns = $derived.by(() => buildPlaces(this.places, this.place, this.context.t()));
  readonly keyboard = $derived.by(() => buildCity(this.context.entry(), this.state, this.context.t()));

  constructor(private readonly context: ModuleContext) {}

  get screen(): Snapshot["screen"] {
    return this.context.snapshot().screen;
  }

  get typing(): boolean {
    return Boolean(this.context.entry());
  }

  opened({ screen, ui }: Snapshot): void {
    if (screen === "weather") [this.day, this.spoken] = [this.spoken, 0];
    else this.type(ui.keyboard);
  }

  /** How many days from today. */
  asked(day: number): void {
    if (this.screen === "weather") this.day = day;
    else this.spoken = day;
  }

  press(event: Press, direction?: Direction): void {
    const { backend } = this.context;
    if (this.screen === "city") this.ontownkey(event, direction);
    else if (event.key === "Escape") void backend.closeScreen();
    else if (direction === "left" || direction === "right") this.day = moveInRow(this.view.focused, this.view.days.length, direction);
    else if (event.key === "Enter" && !event.repeat) void backend.show("city");
  }

  turn(by: -1 | 1): void {
    if (this.screen === "weather") this.press({ key: "", repeat: false }, by < 0 ? "left" : "right");
  }

  point(index: number): void {
    if (this.screen === "city") this.place = index;
    else this.day = index;
  }

  private ontownkey(event: Press, direction?: Direction): void {
    const { backend, snapshot } = this.context;
    if (event.key === "Escape") {
      this.type(snapshot().ui.keyboard);
    } else if (direction) {
      const by = direction === "up" ? -1 : direction === "down" ? 1 : 0;
      this.place = Math.max(0, Math.min(this.places.length - 1, this.place + by));
    } else if (!event.repeat) {
      const chosen = this.places[this.place];
      if (chosen) void backend.callModule("weather", "choose", chosen).then(() => this.back());
    }
  }

  private back(): Promise<void> {
    return this.context.backend.show(this.context.fromSettings() ? "settings" : "weather");
  }

  private type(keyboard: string): void {
    const { backend, entry, setEntry, dictate } = this.context;
    this.state = "";
    this.places = [];
    const typed: Entry = new Entry({
      use: "text",
      keyboard,
      maxLength: 60,
      dictate,
      cancel: () => void this.back(),
      changing: () => {
        if (this.state === "searching") return false;
        this.state = "";
        return true;
      },
      submit: (name) => {
        if (this.state === "searching") return;
        if (name.length < 2) return void (this.state = "short");
        this.state = "searching";
        void backend.callModule<Place[] | null>("weather", "search", name).then(
          (found) => {
            if (entry() !== typed) return; // the screen was left meanwhile
            this.state = found?.length ? "" : "none";
            if (!found?.length) return;
            this.places = found;
            this.place = 0;
            setEntry(undefined);
          },
          () => (this.state = "failed"),
        );
      },
    });
    setEntry(typed);
  }
}
