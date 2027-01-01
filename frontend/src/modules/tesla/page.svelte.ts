import type { Direction } from "../../layouts";
import { Entry, type Press } from "../../screens/entry.svelte";
import type { Snapshot } from "../../types";
import type { ModuleContext, ModulePage } from "../module";
import { buildCar, buildLine, buildSetup, carRows, isLine, isSeat, lackOf, setupRows, wished, type Line, type SetupRow, type SetupState } from "./tesla";
import type { Order, Problem } from "./types";

/** Several presses make one order: each of them is paid for. */
export const settling = 1000;

/** The car, and what it takes to reach it. */
export class TeslaPage implements ModulePage {
  private row = $state(0);
  /** What was asked and that the car has not done yet. */
  private draft = $state.raw<Order>({});
  private sent: Order | undefined;
  private timer: ReturnType<typeof setTimeout> | undefined;
  private outcome = $state<Problem | "">("");

  private step = $state<SetupRow>("domain");
  private result = $state<SetupState["outcome"]>("");
  private checking = $state(false);
  private pairing = $state(false);
  private asking = $state<number>();
  private line = $state<Line>("domain");
  private refused = $state(false);
  /** An answer that comes after the screen was left is of no use. */
  private visit = {};

  constructor(private readonly context: ModuleContext) {}

  get screen(): Snapshot["screen"] {
    return this.context.snapshot().screen;
  }

  get typing(): boolean {
    return this.screen === "teslasetup" && Boolean(this.context.entry());
  }

  get view() {
    const { snapshot, now, t } = this.context;
    return buildCar(snapshot(), { focused: this.row, draft: this.draft, outcome: this.outcome }, now(), t());
  }

  get setup() {
    const { snapshot, t } = this.context;
    const { step: focused, result: outcome, checking, pairing, asking } = this;
    return buildSetup(snapshot(), { focused, outcome, checking, pairing, asking }, t());
  }

  get keyboard() {
    const { entry, snapshot, t } = this.context;
    return buildLine(entry(), this.line, this.refused, snapshot(), t());
  }

  opened(next: Snapshot): void {
    this.visit = {};
    if (next.screen === "teslasetup") {
      const { domain, client, secret, key } = next.tesla;
      this.step = !domain ? "domain" : !client ? "client" : !secret ? "secret" : !key ? "key" : "signin";
      this.result = "";
      this.checking = this.pairing = false;
      this.asking = undefined;
      return;
    }
    this.row = 0;
    this.outcome = "";
    if (next.tesla.signedIn && next.tesla.problem !== "signin") void this.refresh(false);
  }

  asked(): void {}

  press(event: Press, direction?: Direction): void {
    if (this.screen === "teslasetup") this.onsetup(event, direction);
    else this.oncar(event, direction);
  }

  point(index: number): void {
    if (this.screen !== "teslasetup") this.row = Math.max(0, Math.min(carRows.length - 1, index));
    else if (this.asking !== undefined) this.asking = index;
    else this.choose(setupRows(this.context.snapshot().tesla)[index] ?? this.step);
  }

  // --- The car

  private oncar(event: Press, direction?: Direction): void {
    const { backend, snapshot } = this.context;
    const { tesla } = snapshot();
    if (event.key === "Escape") {
      if (event.repeat) return;
      if (this.timer) void this.send();
      void backend.closeScreen();
      return;
    }
    const lack = lackOf(snapshot());
    if (lack || !tesla.car) {
      if (direction || event.repeat || lack === "reading") return;
      if (lack === "nothing") void this.refresh(true);
      else void backend.show("teslasetup");
      return;
    }
    const row = carRows[this.row]!;
    const car = wished(tesla.car, this.draft);
    if (direction === "up" || direction === "down") {
      this.row = Math.max(0, Math.min(carRows.length - 1, this.row + (direction === "up" ? -1 : 1)));
      this.outcome = "";
    } else if (direction) {
      const by = direction === "left" ? -1 : 1;
      if (row === "target") this.ask({ target: Math.max(car.min, Math.min(car.max, car.target + by / 2)) });
      else if (isSeat(row)) this.warm(row, Math.max(0, Math.min(3, car[row] + by)));
    } else if (!event.repeat) {
      if (row === "climate") this.ask({ climate: !car.climate });
      else if (isSeat(row)) this.warm(row, (car[row] + 1) % 4);
      else if (row === "refresh" && !tesla.busy) void this.refresh(tesla.asleep);
    }
  }

  private warm(seat: "driver" | "passenger" | "rear", level: number): void {
    const car = wished(this.context.snapshot().tesla.car!, this.draft);
    // The car only heats them with the climate.
    this.ask(level > 0 && !car.climate ? { [seat]: level, climate: true } : { [seat]: level });
  }

  private ask(change: Order): void {
    this.outcome = "";
    this.draft = { ...this.draft, ...change };
    clearTimeout(this.timer);
    this.timer = setTimeout(() => void this.send(), settling);
  }

  private async send(): Promise<void> {
    clearTimeout(this.timer);
    this.timer = undefined;
    if (this.sent) return; // what follows goes after it
    const order = (this.sent = this.draft);
    let outcome: Problem | "";
    try {
      outcome = await this.context.backend.callModule<Problem | "">("tesla", "command", order);
    } catch {
      outcome = "failed";
    }
    this.sent = undefined;
    // Only what was not changed again since.
    const left = Object.entries(this.draft).filter(([name, value]) => order[name as keyof Order] !== value);
    this.draft = Object.fromEntries(left);
    this.outcome = outcome;
    if (left.length && !this.timer) void this.send();
  }

  private async refresh(wake: boolean): Promise<void> {
    const { visit } = this;
    this.outcome = "";
    let outcome: Problem | "";
    try {
      outcome = await this.context.backend.callModule<Problem | "">("tesla", "refresh", { wake });
    } catch {
      outcome = "failed";
    }
    if (this.visit === visit) this.outcome = outcome;
  }

  // --- The setup

  private choose(step: SetupRow): void {
    if (step === this.step) return;
    this.step = step;
    this.result = "";
  }

  private onsetup(event: Press, direction?: Direction): void {
    const { backend, snapshot, fromSettings } = this.context;
    const { tesla } = snapshot();
    if (this.asking !== undefined) {
      const answer = this.asking;
      if (direction) this.asking = direction === "left" ? 0 : direction === "right" ? 1 : answer;
      else if (!event.repeat) {
        this.asking = undefined;
        if (event.key === "Enter" && answer === 1) void this.forget();
      }
    } else if (this.pairing) {
      if (!direction && !event.repeat) this.pairing = false;
    } else if (event.key === "Escape") {
      if (!event.repeat) {
        this.visit = {};
        void backend.show(fromSettings() ? "settings" : "tesla");
      }
    } else if (direction) {
      const rows = setupRows(tesla);
      const by = direction === "up" ? -1 : direction === "down" ? 1 : 0;
      this.choose(rows[Math.max(0, Math.min(rows.length - 1, rows.indexOf(this.step) + by))]!);
    } else if (!event.repeat && !this.checking) {
      const { step } = this;
      if (isLine(step)) this.write(step);
      else if (step === "key") void this.call("key", null, () => (this.result = "saved"));
      else if (step === "signin") void this.sign(tesla.signing);
      else if (step === "pair") this.pairing = true;
      else if (step === "car") void this.call("choose", { index: (tesla.chosen + 1) % tesla.cars.length });
      else this.asking = 0;
    }
  }

  /** It answers why it was refused, or "". */
  private async call(method: string, argument: unknown, done?: () => void): Promise<void> {
    const { visit } = this;
    this.result = "";
    try {
      const answer = await this.context.backend.callModule<Problem | "">("tesla", method, argument);
      if (this.visit !== visit) return;
      if (done) done();
      else this.result = answer;
    } catch {
      if (this.visit === visit) this.result = "lost";
    }
  }

  private async sign(signing: boolean): Promise<void> {
    if (signing) return this.call("cancel", null);
    const { visit } = this;
    this.checking = true;
    await this.call("signin", null);
    if (this.visit === visit) this.checking = false;
  }

  private async forget(): Promise<void> {
    await this.call("forget", null);
    if (!this.result) this.step = "domain";
  }

  private write(line: Line): void {
    const { backend, snapshot, setEntry } = this.context;
    const { visit } = this;
    this.line = line;
    this.refused = false;
    this.result = "";
    setEntry(
      new Entry({
        use: line === "domain" ? "address" : line === "secret" ? "secret" : "web",
        exact: true,
        keyboard: snapshot().ui.keyboard,
        value: line === "domain" ? snapshot().tesla.domain : "",
        maxLength: 200,
        cancel: () => setEntry(undefined),
        submit: async (value) => {
          if (!value) return setEntry(undefined);
          let answer: string;
          try {
            answer = await backend.callModule<string>("tesla", "set", { field: line, value });
          } catch {
            answer = "invalid";
          }
          if (this.visit !== visit) return;
          this.refused = answer !== "";
          if (this.refused) return;
          this.step = ({ domain: "client", client: "secret", secret: "key" } as const)[line];
          setEntry(undefined);
        },
      }),
    );
  }
}
