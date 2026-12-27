import type { Backend } from "../backend";
import type { Messages } from "../i18n";
import type { Direction } from "../layouts";
import { locate, type Place } from "../layouts/grid";
import type { KeyboardView, ListView, Snapshot } from "../types";
import { buildEntry } from "./build";
import { buildConnections, isConnection, linesOf, needsAnswer, type Act, type Answer, type ConnectionScreen, type Line } from "./connections";
import { connectionsTextsFor } from "./connections.texts";
import { Entry, type Press } from "./entry.svelte";

interface Context {
  backend: Backend;
  snapshot(): Snapshot;
  t(): Messages;
  /** The line being typed, which the page owns. */
  entry(): Entry | undefined;
  setEntry(entry: Entry | undefined): void;
}

const top = (): Place => ({ id: "", index: 0 });

/** The place of the mouse for the answers of a question. */
const answers = 2;

/** The screens of the Wi-Fi, of Ethernet and of the Bluetooth. */
export class ConnectionsPage {
  /** Kept while its screen slides away. */
  private screen = $state<ConnectionScreen>("wifi");
  private place = $state<Place>(top());
  /** The network whose actions are listed, and the focused one. */
  private network = $state("");
  private action = $state<Place>(top());
  private asking = $state<{ act: Act; focused: number }>();
  private matching = $state(0);
  private doing = $state("");
  private failed = $state<{ id: string; answer: Answer }>({ id: "", answer: "" });
  /** What the line being typed is for: a network, or the code of a device. */
  private typed = $state<{ title: string; network?: string }>({ title: "" });
  private message = $state<Answer | "short" | "checking">("");
  /** What the device asked last, for each question to start on Cancel. */
  private asked = "";
  /** Counts the visits: what one began does not write in the next. */
  private visit = 0;

  constructor(private readonly context: Context) {}

  private get text() {
    return connectionsTextsFor(this.context.snapshot().ui.language);
  }

  private get lines(): Line[] {
    return linesOf(this.screen, this.network, this.context.snapshot(), this.text, this.context.t().locale);
  }

  /** The actions of a network show, and it is still there. */
  private get inside(): boolean {
    return this.network !== "" && this.lines[0]?.id !== "wifi";
  }

  private get focused(): number {
    return locate(this.lines.map(({ id }) => id), this.inside ? this.action : this.place);
  }

  /** Called with each snapshot. */
  follow(next: Snapshot, before?: Snapshot): void {
    if (next.screen !== before?.screen) {
      this.visit++;
      this.asked = "";
      this.asking = undefined;
      this.doing = "";
      this.failed = { id: "", answer: "" };
      this.network = "";
      this.place = top();
      if (isConnection(next.screen)) this.screen = next.screen;
    }
    if (next.screen !== "bluetooth") return;
    const { id, name, ask } = next.connections.bluetooth.pairing;
    const asked = ask && `${ask} ${id}`;
    if (asked === this.asked) return;
    this.asked = asked;
    this.matching = 0;
    // Whatever was asked before is over.
    if (this.context.entry()) this.context.setEntry(undefined);
    if (ask === "enter") this.typeCode(name);
  }

  view(t: Messages): ListView {
    const { network, focused, asking, matching, doing, failed } = this;
    return buildConnections(this.screen, this.context.snapshot(), { network, focused, asking, matching, doing, failed }, t, this.text);
  }

  keyboard(t: Messages): KeyboardView {
    const { password, code, answers } = this.text;
    const { message } = this;
    const network = this.typed.network !== undefined;
    const said = message === "" ? (network ? password : code).hint : message === "short" || message === "checking" ? password[message] : answers[message];
    return {
      ...buildEntry(this.context.entry(), t),
      title: this.typed.title,
      hue: 250,
      placeholder: (network ? password : code).placeholder,
      message: said,
      alert: message !== "" && message !== "checking",
    };
  }

  press(event: Press, direction?: Direction): void {
    const { backend } = this.context;
    const { pairing } = this.context.snapshot().connections.bluetooth;
    const pairs = this.screen === "bluetooth" && pairing.id !== "";
    if (pairs && pairing.ask === "match") {
      if (direction) this.matching = side(direction, this.matching);
      else if (!event.repeat) void backend.connections.answerPairing("", event.key === "Enter" && this.matching === 1);
    } else if (this.asking) {
      const { act, focused } = this.asking;
      if (direction) return void (this.asking = { act, focused: side(direction, focused) });
      if (event.repeat) return;
      this.asking = undefined;
      if (event.key === "Enter" && focused === 1) void this.change(act);
    } else if (event.key === "Escape" || direction === "left") {
      if (event.repeat) return;
      if (pairs) {
        if (!direction) void backend.connections.answerPairing("", false);
      } else if (this.inside) {
        this.network = "";
        this.failed = { id: "", answer: "" };
      } else void backend.show("settings");
    } else if (this.view(this.context.t()).panel) {
      // Only Back does something here.
    } else if (direction === "up" || direction === "down") {
      this.focus(this.focused + (direction === "up" ? -1 : 1));
    } else if (!event.repeat) {
      const line = this.lines[this.focused];
      if (line?.act && (!direction || line.act.do === "open")) this.enter(line.act);
    }
  }

  /** With the mouse. */
  point(index: number, row: number): void {
    if (row === answers) {
      if (this.asking) this.asking = { ...this.asking, focused: index };
      else this.matching = index;
    } else if (!this.asking) this.focus(index);
  }

  private focus(index: number): void {
    const { lines } = this;
    const place = { index: Math.max(0, Math.min(lines.length - 1, index)), id: "" };
    place.id = lines[place.index]?.id ?? "";
    if (place.id !== this.failed.id) this.failed = { id: "", answer: "" };
    if (this.inside) this.action = place;
    else this.place = place;
  }

  private enter(act: Act): void {
    // One change at a time.
    if (this.doing) return;
    this.failed = { id: "", answer: "" };
    if (act.do === "open") {
      this.network = act.id;
      this.action = top();
    } else if (act.do === "search") void this.context.backend.connections.searchBluetooth();
    else if (act.do === "type") this.typePassword(act.id);
    else if (needsAnswer(act, this.text)) this.asking = { act, focused: 0 };
    else void this.change(act);
  }

  private async change(act: Act): Promise<void> {
    const { visit, focused, network } = this;
    const id = this.lines[focused]?.id ?? "";
    // For the focus to stay on it, wherever it goes.
    this.focus(focused);
    this.doing = id;
    const answer = await this.send(act).catch((): Answer => "failed");
    if (visit !== this.visit) return;
    this.doing = "";
    // Giving up is no failure. A known network whose password has changed needs the new one.
    if (act.do === "join" && answer === "password") this.typePassword(act.id, answer);
    else if (answer && answer !== "cancelled") this.failed = { id, answer };
    // Its actions are no longer the same. The user may be in another one by now.
    else if (this.network === network) this.network = "";
  }

  private send(act: Act): Promise<Answer> {
    const { connections } = this.context.backend;
    switch (act.do) {
      case "wifi":
        return connections.switchWiFi(act.on);
      case "bluetooth":
        return connections.switchBluetooth(act.on);
      case "join":
        return connections.joinWiFi(act.id, "");
      case "leave":
        return connections.leaveWiFi();
      case "forget":
        return connections.forgetWiFi(act.id);
      case "forgetDevice":
        return connections.forgetBluetooth(act.id);
      case "pair":
        return connections.pairBluetooth(act.id);
      default:
        return Promise.resolve("");
    }
  }

  private typePassword(network: string, message: Answer = ""): void {
    const { setEntry, entry, snapshot, backend } = this.context;
    this.message = message;
    this.typed = { title: snapshot().connections.wifi.networks?.find(({ id }) => id === network)?.name ?? "", network };
    const typed: Entry = new Entry({
      use: "secret",
      keyboard: snapshot().ui.keyboard,
      maxLength: 64,
      // The connection goes on, and the list tells how it ends.
      cancel: () => setEntry(undefined),
      changing: () => {
        if (this.message === "checking") return false;
        this.message = "";
        return true;
      },
      submit: (password) => {
        if (this.message === "checking") return;
        if ([...password].length < 8) return void (this.message = "short");
        this.message = "checking";
        void backend.connections.joinWiFi(network, password).catch((): Answer => "failed").then((answer) => {
          if (entry() !== typed) return; // it was left meanwhile
          this.message = answer;
          if (answer) return;
          this.network = "";
          this.place = { id: network, index: 0 };
          setEntry(undefined);
        });
      },
    });
    setEntry(typed);
  }

  private typeCode(name: string): void {
    const { setEntry, snapshot, backend } = this.context;
    this.message = "";
    this.typed = { title: this.text.code.title(name) };
    setEntry(
      new Entry({
        use: "text",
        exact: true,
        keyboard: snapshot().ui.keyboard,
        maxLength: 16,
        cancel: () => {
          setEntry(undefined);
          void backend.connections.answerPairing("", false);
        },
        submit: (code) => {
          if (!code) return;
          setEntry(undefined);
          void backend.connections.answerPairing(code, true);
        },
      }),
    );
  }
}

const side = (direction: Direction, focused: number): number => (direction === "left" ? 0 : direction === "right" ? 1 : focused);
