import type { Direction } from "../../layouts";
import { locate, moveInRow, type Place } from "../../layouts/grid";
import { Entry, type Press } from "../../screens/entry.svelte";
import type { Snapshot } from "../../types";
import type { ModuleContext, ModulePage } from "../module";
import {
  arranged, buildDetails, buildForm, buildLine, buildTorrents, changeOf, correctionOf, draftOf, filtersOf, formRows, isBlocked, keeps, lacks, userOf,
  type DetailsState, type Draft, type FormRow, type Line, type Outcome,
} from "./torrents";
import type { ConnectResult, DetailsView, FilterId, Torrent } from "./types";

/** How long qBittorrent may take to show that it obeyed. */
export const patience = 6000;
/** OK waits that long when what it does has just changed: the press may be a second one. */
export const settling = 800;

const start = (): Place => ({ id: "", index: 0 });

/** Which row corrects what went wrong. The others are tried again. */
const corrections: Partial<Record<Outcome, FormRow>> = { invalid: "address", other: "address", refused: "password" };
/** What to do after a line is written. */
const following: Record<Line, FormRow> = { address: "connect", user: "password", password: "connect" };

/** The downloads, the details of one, and the connection. */
export class QBittorrentPage implements ModulePage {
  private filter = $state<FilterId>("all");
  /** Where the user put the focus. */
  private place = $state.raw(start());
  /** Where it has gone since: it stays on its download, that refreshes move. */
  private followed = { from: this.place, at: this.place };
  /** The one whose details show. */
  private open = $state.raw<Torrent>();
  /** As it last was, for the details not to become those of another one. */
  private last: Torrent | undefined;
  private action = $state(0);
  /** What the first button of the details does, and since when. */
  private offered = "";
  private changed = 0;
  /** Asked for by Discover: its details open with the screen. */
  private wanted = "";
  private change = $state.raw<{ id: string; action: string }>();
  private problem = $state<DetailsState["problem"]>("");

  private draft = $state.raw<Draft>({ address: "", user: "", password: "" });
  private row = $state<FormRow>("address");
  private outcome = $state<Outcome>("");
  private asking = $state<number>();
  private line = $state<Line>();
  /** An answer that comes after the screen was left is of no use. */
  private visit = {};

  constructor(private readonly context: ModuleContext) {}

  get screen(): Snapshot["screen"] {
    return this.context.snapshot().screen;
  }

  get typing(): boolean {
    return this.screen === "qbittorrent-setup" && Boolean(this.context.entry());
  }

  get view() {
    const { snapshot, now, t } = this.context;
    return buildTorrents(snapshot(), { filter: this.filter, focused: this.focused }, now(), t());
  }

  /** Undefined while they are closed. */
  get details(): DetailsView | undefined {
    const { open } = this;
    if (!open || this.blocked) return undefined;
    const now = this.torrent(open.id);
    if (now) this.last = now;
    const torrent = this.last ?? open;
    const offered = now ? changeOf(now).action : "gone";
    if (offered !== this.offered) [this.offered, this.changed] = [offered, Date.now()];
    const busy = Boolean(now) && this.change?.id === open.id && this.change.action === changeOf(torrent).action;
    return buildDetails(torrent, { focused: this.action, gone: !now, busy, problem: this.problem }, this.context.now(), this.context.t());
  }

  get form() {
    const { snapshot, t } = this.context;
    return buildForm(snapshot(), { draft: this.draft, focused: this.rowIndex, outcome: this.outcome, asking: this.asking }, t());
  }

  get keyboard() {
    const { entry, snapshot, t } = this.context;
    return buildLine(entry(), this.line ?? "address", snapshot(), t());
  }

  opened(next: Snapshot): void {
    this.visit = {};
    if (next.screen === "qbittorrent-setup") {
      this.draft = draftOf(next.qbittorrent);
      this.row = correctionOf(next.qbittorrent) ?? "address";
      this.outcome = "";
      this.asking = this.line = undefined;
      return;
    }
    this.filter = "all";
    this.place = start();
    this.close();
    const torrent = next.qbittorrent.torrents.find(({ id }) => id === this.wanted);
    this.wanted = "";
    if (torrent) {
      this.place = { id: torrent.id, index: 0 };
      this.look(torrent);
    }
    // The next look would come by itself, only later.
    this.context.backend.callModule("qbittorrent", "refresh", null).catch(() => {});
  }

  show(id: string): void {
    this.wanted = id;
  }

  asked(): void {
    this.wanted = "";
  }

  press(event: Press, direction?: Direction): void {
    if (this.screen === "qbittorrent-setup") this.onform(event, direction);
    else if (this.details) this.ondetails(event, direction, this.details);
    else this.onlist(event, direction);
  }

  turn(by: -1 | 1): void {
    if (this.screen === "qbittorrent" && !this.details) this.onlist({ key: "", repeat: true }, by < 0 ? "left" : "right");
  }

  point(index: number): void {
    if (this.screen === "qbittorrent-setup") {
      if (this.asking !== undefined) this.asking = index;
      else this.row = this.rows[index] ?? this.row;
    } else if (this.details) this.action = index;
    else this.focus(index);
  }

  // --- The list

  private get torrents(): Torrent[] {
    return this.context.snapshot().qbittorrent.torrents;
  }

  private torrent(id: string): Torrent | undefined {
    return this.torrents.find((torrent) => torrent.id === id);
  }

  /** Something else is to be done first. */
  private get blocked(): boolean {
    return isBlocked(this.context.snapshot().qbittorrent);
  }

  private get focused(): number {
    const { place, followed } = this;
    const ids = arranged(this.torrents, this.filter).map(({ id }) => id);
    const at = followed.from === place ? followed.at : place;
    const index = locate(ids, at);
    // An empty list may fill again.
    this.followed = { from: place, at: ids.length ? { id: ids[index]!, index } : at };
    return index;
  }

  private focus(index: number): void {
    const list = arranged(this.torrents, this.filter);
    const to = Math.max(0, Math.min(list.length - 1, index));
    this.place = { id: list[to]?.id ?? "", index: to };
  }

  private onlist(event: Press, direction?: Direction): void {
    const { backend, snapshot } = this.context;
    if (event.key === "Escape") {
      if (!event.repeat) void backend.closeScreen();
    } else if (this.blocked) {
      if (!direction && !event.repeat && correctionOf(snapshot().qbittorrent)) void backend.show("qbittorrent-setup");
    } else if (direction === "left" || direction === "right") {
      const filters = filtersOf(snapshot().qbittorrent.torrents, this.filter).map(({ id }) => id);
      const next = filters[moveInRow(filters.indexOf(this.filter), filters.length, direction)]!;
      if (next === this.filter) return;
      // The same download when it is there too, else the first one.
      const { id } = arranged(this.torrents, this.filter)[this.focused] ?? { id: "" };
      this.filter = next;
      this.place = { id, index: 0 };
    } else if (direction) {
      this.focus(this.focused + (direction === "up" ? -1 : 1));
    } else if (!event.repeat) {
      const torrent = arranged(this.torrents, this.filter)[this.focused];
      if (torrent) this.look(torrent);
    }
  }

  // --- The details of one

  private look(torrent: Torrent): void {
    this.open = this.last = torrent;
    this.action = 0;
    this.problem = "";
    this.offered = changeOf(torrent).action;
    this.changed = Date.now();
  }

  private close(): void {
    this.open = undefined;
    this.problem = "";
    this.action = 0;
  }

  private ondetails(event: Press, direction: Direction | undefined, { actions, focused }: DetailsView): void {
    if (direction) {
      const by = direction === "up" ? -1 : direction === "down" ? 1 : 0;
      this.action = Math.max(0, Math.min(actions.length - 1, focused + by));
    } else if (event.repeat) {
      return;
    } else if (event.key === "Escape" || actions[focused]?.id === "close") {
      this.close();
    } else if (Date.now() - this.changed < settling) {
      return;
    } else if (!actions[focused]?.busy) {
      void this.obey();
    }
  }

  /** Pauses or resumes. Its download then says so: until it does, the button waits. */
  private async obey(): Promise<void> {
    const { id } = this.open!;
    const { action } = changeOf(this.torrent(id)!);
    const change = (this.change = { id, action });
    this.problem = "";
    const end = (problem: DetailsState["problem"]) => {
      if (this.change !== change) return;
      this.change = undefined;
      const torrent = this.torrent(id);
      if (this.open?.id === id && torrent && changeOf(torrent).action === action) this.problem = problem;
    };
    try {
      await this.context.backend.callModule("qbittorrent", action, id);
      setTimeout(() => end("actionIgnored"), patience);
    } catch {
      end("actionFailed");
    }
  }

  // --- The connection

  private get rows(): FormRow[] {
    return formRows(this.context.snapshot().qbittorrent);
  }

  private get rowIndex(): number {
    return Math.max(0, this.rows.indexOf(this.row));
  }

  private onform(event: Press, direction?: Direction): void {
    if (this.asking !== undefined) return this.onanswer(event, direction, this.asking);
    if (event.key === "Escape") {
      if (!event.repeat) this.leave();
    } else if (this.outcome === "checking") {
      // Only Back does something here.
    } else if (direction) {
      const by = direction === "up" ? -1 : direction === "down" ? 1 : 0;
      this.row = this.rows[Math.max(0, Math.min(this.rows.length - 1, this.rowIndex + by))]!;
    } else if (event.repeat) {
      return;
    } else if (this.row === "connect") {
      void this.connect();
    } else if (this.row === "forget") {
      this.asking = 0;
    } else {
      this.write(this.row);
    }
  }

  private onanswer(event: Press, direction: Direction | undefined, answer: number): void {
    if (direction) this.asking = direction === "left" ? 0 : direction === "right" ? 1 : answer;
    else if (!event.repeat) {
      this.asking = undefined;
      if (event.key === "Enter" && answer === 1) void this.forget();
    }
  }

  private leave(): void {
    this.visit = {};
    void this.context.backend.show(this.context.fromSettings() ? "settings" : "qbittorrent");
  }

  private write(line: Line): void {
    const { snapshot, setEntry } = this.context;
    this.line = line;
    setEntry(
      new Entry({
        use: line === "address" ? "address" : line === "password" ? "secret" : "web",
        exact: true,
        keyboard: snapshot().ui.keyboard,
        value: this.draft[line] ?? "",
        maxLength: 200,
        cancel: () => setEntry(undefined),
        submit: (value) => {
          // Nothing written is not the wish to have no password.
          const untouched = line === "password" && value === "" && this.draft.password === undefined;
          if (!untouched && value !== this.draft[line]) this.outcome = "";
          if (!untouched) this.draft = { ...this.draft, [line]: value };
          this.row = line === "address" && lacks(this.draft, snapshot().qbittorrent) ? "password" : following[line];
          setEntry(undefined);
        },
      }),
    );
  }

  private async connect(): Promise<void> {
    const { backend, snapshot } = this.context;
    const { visit, draft } = this;
    const password = keeps(draft, snapshot().qbittorrent) ? null : (draft.password ?? "");
    this.outcome = "checking";
    let result: Outcome;
    try {
      result = await backend.callModule<ConnectResult>("qbittorrent", "connect", {
        url: draft.address.trim(), user: userOf(draft), password,
      });
      if (this.visit !== visit) return; // the screen was left meanwhile
      if (result === "") return await backend.show("qbittorrent");
    } catch {
      result = "lost";
    }
    if (this.visit !== visit) return;
    this.outcome = result;
    this.row = corrections[result] ?? "connect";
  }

  private async forget(): Promise<void> {
    const { visit } = this;
    try {
      await this.context.backend.callModule("qbittorrent", "forget", null);
      if (this.visit === visit) this.leave();
    } catch {
      if (this.visit === visit) this.outcome = "kept";
    }
  }
}
