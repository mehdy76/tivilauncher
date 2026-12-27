import type { Direction } from "../../layouts";
import { moveInGrid, moveInRow } from "../../layouts/grid";
import { Entry, type Press } from "../../screens/entry.svelte";
import type { Snapshot } from "../../types";
import type { ModuleContext, ModulePage } from "../module";
import { ideaOf } from "./discover";
import { Listing } from "./listing.svelte";
import {
  actionsOf, buildBrowse, buildDetail, buildQualities, buildSearch, buildSeasons, choicesOf, columnsOf, focusedOf, isBarred, nameOf, openSeasons, qualityKey, refusalOf,
  requestKey, requestOf, sources, stateOf, titleKey, type Action, type DetailState, type Said, type SearchState, type Source,
} from "./seerr";
import { ServerPage } from "./server.svelte";
import { seerrTextsFor } from "./texts";
import type { Availability, Calls, Detail, Kind, Quality, Ratings, Request, SeerrList, Title } from "./types";

/** Rows left below the focus when the next page is asked for. */
const ahead = 3;
/** When the buttons change, a press that comes at once was not meant for the new one. In milliseconds. */
const settling = 800;

/** A title over the list, and what is asked about it. Each visit has its own: a late answer finds that it was left. */
class Visit {
  detail = $state.raw<Detail>();
  ratings = $state.raw<Ratings>();
  failed = $state(false);
  sending = $state(false);
  cancelling = $state(false);
  said = $state.raw<Said>();
  /** The request it was opened from. */
  wanted = $state<number>();
  constructor(readonly title: Title) {}
}

/** The lists of the server, a title with what to ask for, and the connection. */
export class SeerrPage implements ModulePage {
  readonly server: ServerPage;

  /** Asked for by Discover: its page opens with the screen. */
  private wanted: Title | undefined;

  private source = $state<Source>("trending");
  /** The chip that has the focus, "" when a title has it. */
  private chip = $state<Source | "">("");
  private titles = $state.raw(this.freshTitles());
  private requests = $state.raw(this.freshRequests());
  private found = $state.raw<Listing<Title>>();
  private searched = $state("");
  /** The list that a search was started from. */
  private before: Source = "trending";
  private searchState = $state<SearchState>("");

  /** Kept while its screen slides away. */
  private visit = $state.raw<Visit>();
  private visiting = $state(false);
  private reads = 0;
  /** Those that wait for an answer, to find them again when their title is opened again. */
  private readonly awaited = new Map<string, Visit>();
  /** What became of a title that was left. */
  private notice = $state("");
  /** The one with the focus, undefined for the first. */
  private action = $state<Action>();
  /** When what OK does last changed by itself. */
  private changed = 0;
  /** The request to cancel, and the answer that has the focus. */
  private asking = $state.raw<DetailState["asking"]>();

  private choosing = $state(false);
  private season = $state(0);
  private chosen = $state.raw<number[]>([]);

  private qualities = $state.raw<Partial<Record<Kind, Quality[]>>>({});
  /** Those asked for since the module was opened. */
  private askedKinds = new Set<Kind>();
  /** Undefined leaves it to the server, which has rules of its own. */
  private quality = $state.raw<Quality>();
  /** The one with the focus in their list, undefined when it is closed. */
  private option = $state<string>();

  readonly view = $derived.by(() => {
    const { items, focused, loading, failed } = this.list;
    const { source, chip, searched, notice } = this;
    return buildBrowse(this.context.snapshot(), { source, chip, searched, items, focused, loading, failed, notice }, this.context.t());
  });
  readonly search = $derived.by(() => buildSearch(this.context.entry(), this.searchState, this.context.snapshot(), this.context.t()));
  private readonly state = $derived.by((): DetailState | undefined => {
    if (!this.visit) return undefined;
    const { title, detail, ratings, failed, sending, cancelling, said, wanted } = this.visit;
    const { action, quality, asking } = this;
    return { title, detail, ratings, failed, wanted, qualities: this.qualities[title.kind] ?? [], quality, action, sending, cancelling, said, asking };
  });
  readonly detail = $derived.by(() => buildDetail(this.context.snapshot(), this.state, this.context.t()));
  readonly seasons = $derived.by(() => buildSeasons(this.state, this.chosen, this.season, this.context.snapshot(), this.context.t()));

  readonly qualityList = $derived.by(() => buildQualities(this.state, this.option ?? "", this.context.snapshot(), this.context.t()));

  constructor(private readonly context: ModuleContext) {
    this.server = new ServerPage(context);
  }

  get screen(): Snapshot["screen"] {
    return this.context.snapshot().screen;
  }

  get typing(): boolean {
    return Boolean(this.context.entry());
  }

  /** A title shows, unless the server cannot be used any more. */
  get detailOpen(): boolean {
    return this.screen === "seerr" && this.visiting && !this.barred;
  }

  get seasonsOpen(): boolean {
    return this.detailOpen && this.choosing;
  }

  get qualitiesOpen(): boolean {
    return this.detailOpen && this.option !== undefined;
  }

  /** The lists can be asked for. */
  get live(): boolean {
    return this.screen === "seerr" && this.context.snapshot().seerr.status === "ready";
  }

  /** What shows changes by itself on the server. */
  get watching(): boolean {
    const { layer } = this.context.snapshot().stage;
    const seen = this.screen === "seerr" && (layer === "" || layer === "home") && !this.typing && !this.barred;
    return seen && (this.visiting || this.source === "requests");
  }

  private get barred(): boolean {
    return isBarred(this.context.snapshot());
  }

  private get list(): Listing<Title> | Listing<Request> {
    if (this.source === "requests") return this.requests;
    if (this.source === "search") return this.found ?? this.titles.trending;
    return this.titles[this.source];
  }

  private call<Method extends keyof Calls>(method: Method, argument: Calls[Method]["argument"]): Promise<Calls[Method]["answer"]> {
    return this.context.backend.callModule("seerr", method, argument);
  }

  private freshTitles(): Record<SeerrList, Listing<Title>> {
    const of = (list: SeerrList) => new Listing(titleKey, (page) => this.call("browse", { list, page }));
    return { trending: of("trending"), movies: of("movies"), series: of("series"), upcoming: of("upcoming") };
  }

  private freshRequests(): Listing<Request> {
    return new Listing(requestKey, (page) => this.call("requests", { page }));
  }

  opened(next: Snapshot): void {
    if (next.screen !== "seerr") return this.server.opened(next);
    this.reset();
    // Its answer may tell that the server is back.
    if (next.seerr.status === "offline") this.load();
    const idea = this.wanted;
    this.wanted = undefined;
    if (idea) this.open(idea);
  }

  show(id: string): void {
    this.wanted = ideaOf(this.context.snapshot(), id);
  }

  /** Asked for aloud: from the start, even when it already shows. */
  asked(): void {
    this.wanted = undefined;
    if (this.screen !== "seerr") return;
    this.context.setEntry(undefined);
    this.reset();
    this.load();
  }

  private reset(): void {
    this.source = this.before = "trending";
    this.chip = this.searched = "";
    this.titles = this.freshTitles();
    this.requests = this.freshRequests();
    this.found = undefined;
    this.qualities = {};
    this.askedKinds = new Set();
    this.leaveTitle();
  }

  /** Asks for the list that shows, unless it is there. */
  load(): void {
    if (!this.list.started) void this.more();
  }

  /** Follows the focus, for the next row to be there before it. */
  private async more(): Promise<void> {
    const { list } = this;
    const before = list.items.length;
    await list.more();
    if (list === this.list && !list.failed && list.items.length > before) this.follow();
  }

  private follow(): void {
    const { list } = this;
    const columns = columnsOf(this.source);
    if (list.focused + ahead * columns >= list.items.length && !list.failed) void this.more();
  }

  /** What may have changed on the server. The focus stays where it is. */
  async refresh(): Promise<void> {
    if (this.visiting) await (this.visit!.sending || this.visit!.cancelling ? undefined : this.read());
    else if (this.source === "requests") await this.requests.refresh();
  }

  press(event: Press, direction?: Direction): void {
    if (this.screen === "seerrserver") return this.server.press(event, direction);
    // Holding a button must not ask twice, nor close more than one thing.
    if (event.repeat && !direction) return;
    if (this.detailOpen && !this.asking && event.key === "Enter" && Date.now() - this.changed < settling) return;
    if (this.seasonsOpen) this.onseasonkey(event, direction);
    else if (this.qualitiesOpen) this.onqualitykey(event, direction);
    else if (this.detailOpen) this.ondetailkey(event, direction);
    else this.onlistkey(event, direction);
  }

  turn(by: -1 | 1): void {
    if (this.screen !== "seerr" || this.detailOpen || this.barred) return;
    const next = sources[sources.indexOf(this.chip || this.source) + by];
    if (!next) return;
    this.notice = "";
    this.choose(next);
    // On the search, it stays there for OK to open the keyboard.
    if (next === this.source) this.chip = "";
  }

  private onlistkey(event: Press, direction?: Direction): void {
    const { list, context } = this;
    const { backend, snapshot } = context;
    this.notice = "";
    if (event.key === "Escape") {
      if (this.source === "search" && !this.barred) this.leaveSearch();
      else void backend.closeScreen();
    } else if (this.barred) {
      if (!direction) void backend.show("seerrserver");
    } else if (!direction && list.items.length === 0 && snapshot().seerr.status === "offline") {
      void this.more();
    } else if (this.chip || list.items.length === 0) {
      this.onchipkey(direction);
    } else if (direction) {
      const to = moveInGrid(list.focused, list.items.length, columnsOf(this.source), direction);
      if (direction === "up" && to === list.focused) return void (this.chip = this.source);
      list.focus(to);
      // Only Down tries again, as the screen says.
      if (!list.failed) this.follow();
      else if (direction === "down" && !event.repeat) void this.more();
    } else {
      const item = list.items[list.focused]!;
      if ("state" in item) this.open(item.title, item.id);
      else this.open(item);
    }
  }

  private onchipkey(direction?: Direction): void {
    const { list } = this;
    const chip = this.chip || this.source;
    if (direction === "left" || direction === "right") {
      this.choose(sources[moveInRow(sources.indexOf(chip), sources.length, direction)]!);
    } else if (direction === "down") {
      this.chip = "";
    } else if (!direction) {
      if (chip === "search" && !(list.failed && this.source === "search")) this.type();
      else if (list.failed) void this.more();
      else this.chip = "";
    }
  }

  /** A list shows as soon as its chip has the focus, like the topics of the news. */
  private choose(chip: Source): void {
    this.chip = chip;
    if (chip === this.source || (chip === "search" && !this.found)) return;
    if (chip === "search") this.before = this.source;
    this.source = chip;
    this.list.focus(0);
    if (chip === "requests") void this.requests.refresh();
    this.load();
  }

  private type(): void {
    this.searchState = "";
    const { snapshot, setEntry, dictate } = this.context;
    setEntry(new Entry({
      use: "text",
      keyboard: snapshot().ui.keyboard,
      value: this.searched,
      maxLength: 100,
      dictate,
      cancel: () => setEntry(undefined),
      changing: () => {
        this.searchState = "";
        return true;
      },
      submit: (text) => {
        if (!text) return void (this.searchState = "short");
        setEntry(undefined);
        if (this.source !== "search") this.before = this.source;
        this.found = new Listing(titleKey, (page) => this.call("search", { text, page }));
        this.searched = text;
        this.source = "search";
        this.chip = "";
        this.load();
      },
    }));
  }

  /** Back to the list that was there, where it was. */
  private leaveSearch(): void {
    this.source = this.before;
    this.chip = this.searched = "";
    this.found = undefined;
    this.load();
  }

  private open(title: Title, request?: number): void {
    this.leaveTitle();
    this.visit = this.awaited.get(titleKey(title)) ?? new Visit(title);
    this.visit.wanted = request;
    this.visiting = true;
    this.changed = Date.now();
    void this.read();
    void this.readQualities(title.kind);
    void this.readRatings();
  }

  private leaveTitle(): void {
    this.visiting = this.choosing = false;
    this.action = this.option = this.quality = this.asking = undefined;
    this.chosen = [];
  }

  private get fourK(): boolean {
    return Boolean(this.quality?.fourK);
  }

  /** What OK does. */
  private get aim(): string {
    if (!this.detailOpen) return "";
    const { detail } = this.visit!;
    if (this.asking) return `answer ${this.asking.request.id}`;
    if (this.seasonsOpen) {
      const season = detail!.seasons[this.season - 1];
      return season ? `season ${season.number} ${stateOf(season, this.fourK)}` : `send ${this.chosen}`;
    }
    const { rows, focused } = this.qualityList;
    if (this.qualitiesOpen) return `quality ${rows[focused]?.id} ${rows[focused]?.disabled}`;
    const action = focusedOf(this.state!);
    if (action === "cancel") return `cancel ${requestOf(detail!, this.visit!.wanted)!.id}`;
    return action === "all" || action === "rest" ? `request ${openSeasons(detail!, this.fourK)}` : `${action}`;
  }

  /** What the server tells: the focus stays on its button, and OK waits when it would not do the same any more. */
  private change(apply: () => void): void {
    const before = this.aim;
    if (this.state) this.action = focusedOf(this.state);
    apply();
    if (this.option !== undefined && this.qualityList.rows.length === 0) this.option = undefined;
    if (this.aim !== before) this.changed = Date.now();
  }

  /** Reads the title again; what is known stays when the server does not answer. */
  private async read(): Promise<void> {
    const visit = this.visit;
    if (!visit) return;
    const turn = ++this.reads;
    visit.failed = false;
    try {
      const { kind, id } = visit.title;
      const detail = await this.call("title", { kind, id });
      if (turn !== this.reads) return; // it is older than what is known
      // Go writes an empty list as null.
      const requests = detail.requests ?? [];
      this.change(() => {
        visit.detail = { ...detail, genres: detail.genres ?? [], seasons: detail.seasons ?? [], requests };
        this.keepOpen(visit.detail);
        const { asking } = this;
        if (asking && !requests.some(({ id, cancellable }) => id === asking.request.id && cancellable)) {
          this.asking = undefined;
          visit.said = { text: seerrTextsFor(this.context.t()).cancel.gone, alert: true };
        }
      });
      this.mark(visit.title, detail.availability);
    } catch {
      if (turn === this.reads) this.change(() => (visit.failed = true));
    }
  }

  /** Of the chosen seasons, those that can still be asked for. */
  private keepOpen(detail: Detail): void {
    const open = openSeasons(detail, this.fourK);
    this.chosen = this.chosen.filter((season) => open.includes(season));
  }

  /** Once for each kind. Nothing waits for them, and the next title asks again when they did not come. */
  private async readQualities(kind: Kind): Promise<void> {
    const asked = this.askedKinds;
    if (asked.has(kind)) return;
    asked.add(kind);
    try {
      const qualities = (await this.call("qualities", { kind })) ?? [];
      if (asked === this.askedKinds) this.change(() => (this.qualities = { ...this.qualities, [kind]: qualities }));
    } catch {
      asked.delete(kind);
    }
  }

  /** They come from other sites, later or never: the title does without. */
  private async readRatings(): Promise<void> {
    const visit = this.visit;
    if (!visit) return;
    const { kind, id } = visit.title;
    try {
      visit.ratings = await this.call("ratings", { kind, id });
    } catch {
      // The module has logged it.
    }
  }

  /** For the posters to tell the same as the title. */
  private mark({ kind, id }: Title, availability: Availability): void {
    for (const list of [...Object.values(this.titles), this.found]) {
      if (list?.items.some((item) => item.kind === kind && item.id === id && item.availability !== availability)) {
        list.items = list.items.map((item) => (item.kind === kind && item.id === id ? { ...item, availability } : item));
      }
    }
  }

  private ondetailkey(event: Press, direction?: Direction): void {
    const visit = this.visit!;
    if (this.asking) return this.answer(event, direction);
    if (event.key === "Escape") {
      this.leaveTitle();
      if (this.source === "requests") void this.requests.refresh();
      return;
    }
    const action = focusedOf(this.state!);
    if (direction) {
      const actions = actionsOf(this.state!);
      if (action) this.action = actions[moveInRow(actions.indexOf(action), actions.length, direction)];
      visit.said = undefined;
      return;
    }
    if (visit.sending || visit.cancelling) return;
    visit.said = undefined;
    if (action === "retry") void this.read();
    else if (action === "request") void this.send([]);
    else if (action === "all" || action === "rest") void this.send(openSeasons(visit.detail!, this.fourK));
    else if (action === "seasons") this.chooseSeasons(visit.detail!);
    else if (action === "quality" || action === "4k") this.chooseQuality(visit.detail!);
    else if (action === "cancel") this.asking = { request: requestOf(visit.detail!, visit.wanted)!, focused: 0 };
  }

  private chooseQuality(detail: Detail): void {
    const choices = choicesOf(detail, this.state!.qualities).map(qualityKey);
    const used = qualityKey(this.quality);
    this.option = choices.includes(used) ? used : choices[0];
    this.changed = Date.now();
  }

  private onqualitykey(event: Press, direction?: Direction): void {
    const { rows, focused } = this.qualityList;
    if (event.key === "Escape") {
      this.option = undefined;
      this.changed = Date.now();
    } else if (direction) {
      if (direction === "left" || direction === "right") return;
      this.option = rows[Math.max(0, Math.min(rows.length - 1, focused + (direction === "up" ? -1 : 1)))]!.id;
    } else if (!rows[focused]!.disabled) {
      const detail = this.visit!.detail!;
      this.quality = choicesOf(detail, this.state!.qualities)[focused];
      this.keepOpen(detail);
      // Back on the button that asks for the title.
      this.option = this.action = undefined;
      this.changed = Date.now();
    }
  }

  private chooseSeasons(detail: Detail): void {
    this.choosing = true;
    // After the line that sends.
    this.season = detail.seasons.findIndex(({ number }) => number === openSeasons(detail, this.fourK)[0]) + 1;
  }

  private onseasonkey(event: Press, direction?: Direction): void {
    const visit = this.visit!;
    const { seasons } = visit.detail!;
    if (event.key === "Escape") {
      this.choosing = false;
      this.changed = Date.now();
      visit.said = undefined;
    } else if (direction) {
      if (direction === "left" || direction === "right") return;
      this.season = Math.max(0, Math.min(seasons.length, this.season + (direction === "up" ? -1 : 1)));
      visit.said = undefined;
    } else if (visit.sending) {
      // One thing at a time.
    } else if (this.season === 0) {
      if (this.chosen.length) void this.send(this.chosen);
    } else {
      const season = seasons[this.season - 1]!;
      const { number } = season;
      visit.said = undefined;
      if (stateOf(season, this.fourK) !== "none") return;
      this.chosen = this.chosen.includes(number) ? this.chosen.filter((season) => season !== number) : [...this.chosen, number].toSorted((a, b) => a - b);
    }
  }

  /** Sent once, however long the button is held. */
  private async send(seasons: number[]): Promise<void> {
    const visit = this.visit;
    if (!visit?.detail || visit.sending) return;
    const { fourK } = this;
    const quality = this.quality ? { server: this.quality.server, profile: this.quality.profile, fourK } : null;
    const { kind, id } = visit.title;
    visit.sending = true;
    visit.said = undefined;
    const refusal = await this.answerOf(visit, this.call("request", { kind, id, seasons, quality }).catch(() => "offline" as const));
    const text = seerrTextsFor(this.context.t());
    const here = this.shows(visit);
    this.change(() => {
      visit.sending = false;
      if (!refusal) this.take(visit, seasons, fourK);
      if (!here) return;
      visit.said = refusal ? refusalOf(refusal, this.context.t()) : { text: text.sent, alert: false };
      if (refusal) return;
      this.choosing = false;
      this.chosen = [];
      // Not on the button that asks for all the rest.
      this.action = "seasons";
    });
    if (here) await this.settle();
    else if (refusal) this.notice = text.late.request(nameOf(visit.title, text), text.late.why[refusal] ?? text.late.why.denied);
  }

  /** At once: reading the title again may take a while. */
  private take(visit: Visit, seasons: number[], fourK: boolean): void {
    const detail = visit.detail!;
    const version = fourK ? "availability4k" : "availability";
    const availability = detail[version] === "none" ? "processing" : detail[version];
    const taken = (season: Detail["seasons"][number]) => (seasons.includes(season.number) ? { ...season, [version]: "processing" } : season);
    visit.detail = { ...detail, [version]: availability, seasons: detail.seasons.map(taken) };
    // The posters tell the ordinary version.
    if (!fourK) this.mark(visit.title, availability);
  }

  private async answerOf<Answer>(visit: Visit, asked: Promise<Answer>): Promise<Answer> {
    const key = titleKey(visit.title);
    this.awaited.set(key, visit);
    const answer = await asked;
    this.awaited.delete(key);
    return answer;
  }

  private shows(visit: Visit): boolean {
    return visit === this.visit && this.visiting;
  }

  /** The answer is there: a second press was for the question. */
  private async settle(): Promise<void> {
    this.changed = Date.now();
    await this.read();
  }

  private answer(event: Press, direction?: Direction): void {
    const { request, focused } = this.asking!;
    if (direction) return void (this.asking = { request, focused: moveInRow(focused, 2, direction) });
    this.asking = undefined;
    this.changed = Date.now();
    if (event.key === "Enter" && focused === 1) void this.cancel(request.id);
  }

  private async cancel(id: number): Promise<void> {
    const visit = this.visit!;
    visit.cancelling = true;
    const cancelled = await this.answerOf(visit, this.call("cancel", { id }).catch(() => undefined));
    const text = seerrTextsFor(this.context.t());
    const { done, refused, failed } = text.cancel;
    const here = this.shows(visit);
    this.change(() => {
      visit.cancelling = false;
      if (cancelled && visit.detail) visit.detail = { ...visit.detail, requests: visit.detail.requests.filter((request) => request.id !== id) };
      if (here) visit.said = cancelled ? { text: done, alert: false } : { text: cancelled === undefined ? failed : refused, alert: true };
    });
    if (here) await this.settle();
    else if (!cancelled) this.notice = text.late.cancel(nameOf(visit.title, text), text.late.why[cancelled === undefined ? "offline" : "approved"]);
  }

  /** The mouse: titles, buttons, seasons and qualities are on the first line, chips on the second, answers on the third. */
  point(index: number, line: number): void {
    if (this.screen === "seerrserver") return this.server.point(index, line);
    if (this.asking) {
      if (line === 2) this.asking = { ...this.asking, focused: index };
    } else if (this.seasonsOpen) {
      this.season = index;
    } else if (this.qualitiesOpen) {
      this.option = this.qualityList.rows[index]?.id ?? this.option;
    } else if (this.detailOpen) {
      this.action = actionsOf(this.state!)[index];
    } else if (line === 1) {
      if (sources[index]) this.choose(sources[index]);
    } else {
      this.chip = "";
      this.list.focus(index);
      this.follow();
    }
  }
}
