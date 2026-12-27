import type { Direction } from "../../layouts";
import { moveInRow } from "../../layouts/grid";
import { Entry, type Press } from "../../screens/entry.svelte";
import type { Snapshot } from "../../types";
import type { ModuleContext } from "../module";
import { buildConnect, buildServerMenu, sameServer, serverActions, type ConnectState } from "./seerr";
import type { Calls } from "./types";

/** A key has about 70 characters. */
const longest = 300;

/** The screen that connects the server: its address, then its key. */
export class ServerPage {
  private focused = $state(0);
  /** Answer that has the focus, while forgetting the server waits for one. */
  private asking = $state<number>();
  private forgetFailed = $state(false);
  private forgetting = false;

  private step = $state<"address" | "key">("address");
  private state = $state<ConnectState>("");
  private address = $state("");
  /** Typed, but not taken because of the address: it is too long to be typed again. */
  private key = "";

  readonly menu = $derived.by(() => buildServerMenu(this.context.snapshot(), this.focused, this.asking, this.forgetFailed, this.context.t()));
  readonly keyboard = $derived.by(() => buildConnect(this.context.entry(), this.step, this.state, this.kept, this.context.snapshot(), this.context.t()));

  constructor(private readonly context: ModuleContext) {}

  /** An empty key keeps the present one, which the server must still take. */
  private get kept(): boolean {
    const { address, status } = this.context.snapshot().seerr;
    return status !== "refused" && sameServer(this.address, address);
  }

  opened({ seerr, ui }: Snapshot): void {
    this.focused = 0;
    this.asking = undefined;
    this.forgetFailed = false;
    this.key = "";
    this.address = seerr.address;
    // Without a server, there is nothing to choose. Without its key, only one thing to do.
    if (!seerr.address) this.typeAddress(ui.keyboard);
    else if (seerr.status === "refused") this.focused = serverActions.indexOf("key");
  }

  press(event: Press, direction?: Direction): void {
    if (event.repeat && !direction) return;
    if (this.asking !== undefined) return this.answer(event, direction);
    if (event.key === "Escape") return void this.back();
    if (direction) {
      if (direction === "up" || direction === "down") this.focus(this.focused + (direction === "up" ? -1 : 1));
      return;
    }
    const { address } = this.context.snapshot().seerr;
    const { keyboard } = this.context.snapshot().ui;
    const action = serverActions[this.focused];
    this.address = address;
    this.key = "";
    if (action === "address") this.typeAddress(keyboard);
    else if (action === "key") this.typeKey(keyboard);
    else this.asking = 0;
  }

  point(index: number, line: number): void {
    if (this.asking === undefined) this.focus(index);
    else if (line === 2) this.asking = index;
  }

  private focus(index: number): void {
    this.focused = Math.max(0, Math.min(serverActions.length - 1, index));
    this.forgetFailed = false;
  }

  private answer(event: Press, direction?: Direction): void {
    if (direction) return void (this.asking = moveInRow(this.asking!, 2, direction));
    const yes = event.key === "Enter" && this.asking === 1;
    this.asking = undefined;
    if (!yes || this.forgetting) return;
    this.forgetting = true;
    void this.context.backend
      .callModule<Calls["forget"]["answer"]>("seerr", "forget", null)
      .then(() => (this.stays() ? this.back() : undefined), () => (this.forgetFailed = true))
      .finally(() => (this.forgetting = false));
  }

  private stays(): boolean {
    return this.context.snapshot().screen === "seerrserver";
  }

  private back(): Promise<void> {
    return this.context.backend.show(this.context.fromSettings() ? "settings" : "seerr");
  }

  private changing(): boolean {
    if (this.state === "checking") return false;
    this.state = "";
    return true;
  }

  private typeAddress(keyboard: string, state: ConnectState = ""): void {
    this.step = "address";
    this.state = state;
    const typed: Entry = new Entry({
      use: "address",
      keyboard,
      value: this.address,
      cancel: () => (this.context.snapshot().seerr.address ? this.context.setEntry(undefined) : void this.back()),
      changing: () => this.changing(),
      submit: (address) => {
        if (this.state === "checking") return;
        if (!address) return void (this.state = "missing");
        this.address = address;
        if (this.key) void this.connect(typed, this.key);
        else this.typeKey(keyboard, true);
      },
    });
    this.context.setEntry(typed);
  }

  private typeKey(keyboard: string, afterAddress = false): void {
    this.step = "key";
    this.state = "";
    const typed: Entry = new Entry({
      use: "web",
      keyboard,
      maxLength: longest,
      cancel: () => (afterAddress ? this.typeAddress(keyboard) : this.context.setEntry(undefined)),
      changing: () => this.changing(),
      submit: (value) => {
        if (this.state === "checking") return;
        const key = value.replace(/\s/g, ""); // a copy often takes one along
        if (!key && !this.kept) return void (this.state = "missing");
        void this.connect(typed, key);
      },
    });
    this.context.setEntry(typed);
  }

  private async connect(typed: Entry, key: string): Promise<void> {
    const { backend, entry, snapshot } = this.context;
    this.state = "checking";
    const argument: Calls["connect"]["argument"] = { address: this.address, key };
    const result = await backend.callModule<Calls["connect"]["answer"]>("seerr", "connect", argument).catch(() => "failed" as const);
    if (entry() !== typed) return; // the screen was left meanwhile
    if (!result) return this.back();
    const { keyboard } = snapshot().ui;
    // The address is to be corrected, and the key is kept until then.
    if (this.step === "key" && result !== "key" && result !== "failed") {
      this.key = key;
      this.typeAddress(keyboard, result);
    } else if (this.step === "address" && result === "key") {
      this.key = "";
      this.typeKey(keyboard, true);
      this.state = result;
    } else {
      this.state = result;
    }
  }
}
