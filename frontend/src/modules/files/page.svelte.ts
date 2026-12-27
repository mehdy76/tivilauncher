import type { Direction } from "../../layouts";
import { locate, moveInGrid, type Place } from "../../layouts/grid";
import { pageWidth } from "../../scale.svelte";
import type { Press } from "../../screens/entry.svelte";
import type { ModuleContext, ModulePage } from "../module";
import { Entry } from "../../screens/entry.svelte";
import type { Explorer } from "./explorers";
import { actionOf, atEndOf, buildDeletion, buildFolder, buildOptions, buildPhoto, buildRename, buildStart, canForget, detailIds, isFavourite, joined, keep, letterOf, moveInGroups, onlyHidden, optionsFor, parts, phonesId, refusalOf, shorten, sorted, stride, type Deletion, type OptionId } from "./files";
import { infoFor, slideLimit, slideSeconds } from "./pictures";
import { filesTextsFor } from "./texts";
import type { FileEntry, Listing, Outcome, Sort, Start, Status, Volume } from "./types";

/** A folder that answers sooner replaces the one before it at once, without a word in between. */
export const patience = 250;
/** After that, the page says that the disk is what is slow. */
export const lateness = 4000;
/** How often the drives are looked at, which asks nothing of the disks. */
export const interval = 3000;
/** Two repeats of a held key are closer than that. */
const heldGap = 250;

/** A folder between the first screen and the one that shows. */
interface Level {
  path: string;
  name: string;
  /** As it last was. Undefined until it answers. */
  listing: Listing | undefined;
  /** Its focus, by the name of the entry. */
  place: Place;
}

const top = (): Place => ({ id: "", index: 0 });

/** Cards in a row of the first screen. */
export const startColumns = (): number => (pageWidth() - 192 >= 1500 ? 3 : 2);

/** Photos in a line of the grid, all of about the same width. */
export const gridColumns = (): number => Math.max(3, Math.min(7, Math.round((pageWidth() - 192) / 345)));

/** The drives, then the folders: one of the applications of the explorer. */
export class FilesPage implements ModulePage {
  private start = $state.raw<Start | "failed">();
  private volumes = $state.raw<Record<string, Volume>>({});
  private startPlace = $state.raw(top());
  private levels = $state.raw<Level[]>([]);
  private late = $state(false);
  /** Kept until the launcher stops, for all the folders. */
  private sort = $state.raw<Sort>({ by: "name", reversed: false }); // that of the explorer
  private hidden = $state(false);
  /** What the panel on the right lists. Undefined while it is closed. */
  private options = $state.raw<readonly OptionId[]>();
  private option = $state(0);
  /** What is asked about before it is deleted. */
  private deletion = $state.raw<Deletion>();
  private renamed = $state.raw<{ path: string; entry: FileEntry }>();
  /** Why the new name was refused. */
  private problem = $state("");
  /** What is being done, or why it was not. */
  private said = $state("");
  /** One change at a time. */
  private changing = false;
  /** Those that phones made, when the folder was last read. */
  private changes = 0;
  /** The arrow went too far for the list to slide there. */
  private leaping = $state(false);
  /** Only the answer to the latest request counts. */
  private request = 0;
  private pending = "";
  private timers: ReturnType<typeof setTimeout>[] = [];
  private held = { direction: "" as Direction | "", since: 0, last: 0 };

  /** The focused photo is alone on the screen. */
  private viewing = $state(false);
  /** The slideshow. */
  private sliding = $state(false);
  private info = $state(false);
  private infoTimer: ReturnType<typeof setTimeout> | undefined;
  /** When a key was last pressed over a photo. */
  private pressed = 0;
  /** When the last photo was taken, by its id. */
  private date = $state.raw({ id: "", taken: 0 });
  private dating = false;
  /** Pictures of the folders, by their path, "" for none. */
  private covers = $state.raw<Record<string, string>>({});
  private covering = false;

  private looks = 0;
  /** The drives that have not answered yet. */
  private readonly asking = new Set<string>();

  private readonly level = $derived(this.levels.at(-1));
  private readonly listing = $derived(this.level?.listing);
  private readonly kept = $derived.by(() => keep(this.listing?.entries ?? [], this.explorer));
  private readonly entries = $derived.by(() => sorted(this.kept.entries, this.sort, this.context.t(), this.grid));
  private readonly names = $derived(this.entries.map(({ name }) => name));
  private readonly focused = $derived(this.level ? locate(this.names, this.level.place) : 0);
  private readonly favourites = $derived(this.start && this.start !== "failed" ? this.start.favourites : []);
  private readonly photos = $derived(this.entries.filter(({ picture }) => picture));
  /** The one that is alone on the screen. */
  private readonly photo = $derived.by(() => {
    const entry = this.viewing ? this.entries[this.focused] : undefined;
    return entry?.picture ? entry : undefined;
  });
  /** What the page asks a picture for: the nearest folder of the grid without one. */
  private readonly bare = $derived.by(() => {
    if (!this.grid || !this.level) return "";
    const { path } = this.level;
    const near = 4 * gridColumns();
    let [found, away] = ["", Infinity];
    for (let i = Math.max(0, this.focused - near); i <= Math.min(this.entries.length - 1, this.focused + near); i++) {
      const { kind, name } = this.entries[i]!;
      const folder = joined(path, name);
      if (kind === "folder" && Math.abs(i - this.focused) < away && this.covers[folder] === undefined) [found, away] = [folder, Math.abs(i - this.focused)];
    }
    return found;
  });
  private readonly drawn = $derived.by(() => buildStart(this.explorer, this.start, this.volumes, this.startPlace.id === phonesId ? this.startPlace.index : 0, this.context.snapshot().files.phones, this.context.t()));
  private readonly cards = $derived(this.drawn.groups.flatMap(({ cards }) => cards));
  private readonly startFocused = $derived(locate(this.cards.map(({ id }) => id), this.startPlace));

  readonly first = $derived.by(() => ({ ...this.drawn, focused: this.startFocused, hue: this.hue, note: this.unsaved }));
  readonly one = $derived.by(() => {
    if (!this.photo) return undefined;
    const { photo, date } = this;
    const taken = photo.taken || (date.id === photo.picture ? date.taken || photo.modified : 0);
    return buildPhoto({ photos: this.photos, focused: this.photos.indexOf(photo), taken, playing: this.sliding, info: this.info }, this.context.t());
  });
  /** Undefined on the first screen. */
  readonly folder = $derived.by(() => {
    if (!this.level) return undefined;
    const { path, listing } = this.level;
    const names = this.levels.map(({ name }) => name);
    const { explorer, covers } = this;
    const state = { ...this.kept, explorer, columns: gridColumns(), covers, path, names, listing, entries: this.entries, focused: this.focused, sort: this.sort, favourites: this.favourites, late: this.late };
    const view = buildFolder(state, this.context.t());
    const asks = this.deletion && buildDeletion(this.deletion, this.context.t());
    return { ...view, note: this.said || view.note || this.unsaved, asks, one: this.one, hue: this.hue, leaping: this.leaping };
  });
  /** Undefined while its panel is closed. */
  readonly door = $derived.by(() => {
    if (!this.options || !this.level) return undefined;
    const state = { ids: this.options, focused: this.option, folder: this.level, entry: this.entries[this.focused], sort: this.sort, hidden: this.hidden, favourites: this.favourites };
    return buildOptions(state, this.context.t());
  });

  readonly keyboard = $derived.by(() => buildRename(this.context.entry(), this.renamed?.entry, this.problem, this.hue, this.context.t()));

  private readonly context: ModuleContext;
  private readonly explorer: Explorer;

  constructor(context: ModuleContext, explorer: Explorer) {
    [this.context, this.explorer, this.sort] = [context, explorer, explorer.sort];
  }

  private get grid(): boolean {
    return this.explorer.only === "picture";
  }

  /** That of the tile, which can be changed. */
  private get hue(): number {
    return this.context.snapshot().apps.find(({ view }) => view === this.explorer.id)?.hue ?? this.explorer.hue;
  }

  /** The favourites are settings, which could not be written. */
  private get unsaved(): string {
    const text = this.context.t().settings;
    return this.context.snapshot().settings.unsaved ? text.unsaved : "";
  }

  get open(): boolean {
    return this.context.snapshot().screen === this.explorer.id;
  }

  get typing(): boolean {
    return Boolean(this.context.entry());
  }

  /** On the TV, and not under an application. */
  get showing(): boolean {
    return this.open && ["", "home"].includes(this.context.snapshot().stage.layer);
  }

  /** The slideshow may go on. */
  get slides(): boolean {
    return this.showing && !this.context.snapshot().menu.open;
  }

  /** A folder in sight has no picture yet. */
  get uncovered(): boolean {
    return this.showing && this.bare !== "";
  }

  get playing(): boolean {
    return this.sliding;
  }

  get sideways(): boolean {
    return Boolean(this.photo);
  }

  opened(): void {
    this.forget();
    this.leavePhoto();
    this.covers = {};
    this.levels = [];
    this.options = this.deletion = undefined;
    this.said = "";
    this.context.setEntry(undefined);
    this.startPlace = top();
    this.volumes = {};
    void this.look();
  }

  /** Only the screen itself can be asked for aloud. */
  asked(): void {}

  /** While the screen shows: a drive comes and goes. Returns what stops it. */
  watch(): () => void {
    const timer = setInterval(() => void this.look(), interval);
    return () => clearInterval(timer);
  }

  private call<T>(method: string, path = ""): Promise<T> {
    return this.context.backend.callModule<T>("files", method, { path, hidden: this.hidden });
  }

  /** Which drives there are. The disks themselves are only asked about new ones. */
  private async look(): Promise<void> {
    const start = await this.call<Start>("start").catch(() => "failed" as const);
    if (!this.open) return;
    if (start === "failed") {
      if (!this.start) this.start = "failed";
      return;
    }
    // The same again would draw everything again.
    if (JSON.stringify(start) !== JSON.stringify(this.start)) this.start = start;
    const known = Object.entries(this.volumes).filter(([path]) => start.drives.some((drive) => drive.path === path));
    if (known.length < Object.keys(this.volumes).length) this.volumes = Object.fromEntries(known);
    if (!this.level) this.inquire(start);
    await this.follow(start);
    const { changes } = this.context.snapshot().files;
    if (changes === this.changes) return;
    this.changes = changes;
    if (!this.pending && this.listing?.status === "ready") this.refresh();
  }

  /** One that does not answer, or is empty, is asked again now and then. */
  private inquire({ drives }: Start): void {
    this.looks++;
    for (const { path } of drives) {
      const { status } = this.volumes[path] ?? {};
      if (!this.asking.has(path) && status !== "ready" && (!status || this.looks % 5 === 0)) void this.ask(path);
    }
  }

  private async ask(path: string): Promise<void> {
    this.asking.add(path);
    const volume = await this.call<Volume>("drive", path).catch((): Volume => ({ status: "failed", label: "", total: 0, free: 0 }));
    this.asking.delete(path);
    this.volumes = { ...this.volumes, [path]: volume };
  }

  /** The folder that shows, when its drive leaves or comes back. */
  private async follow({ drives }: Start): Promise<void> {
    const level = this.level;
    const letter = level && letterOf(level.path);
    if (!level || !letter) return;
    const drive = drives.find(({ path }) => letterOf(path) === letter);
    const away = level.listing?.status === "unplugged";
    if (!drive) {
      if (!away) this.lose();
      return;
    }
    // A reader keeps its letter without its card.
    const loses = drive.type === "removable" || drive.type === "optical";
    if (!away && (!loses || level.listing?.status !== "ready")) return;
    const status = away && !loses ? "ready" : await this.call<Status>("check", level.path).catch((): Status => "failed");
    if (this.level !== level) return;
    if (away && status === "ready") this.load(level);
    else if (!away && status === "unplugged") this.lose();
  }

  private lose(): void {
    this.forget();
    this.leavePhoto();
    this.options = this.deletion = undefined;
    if (this.renamed) this.leaveName();
    this.change({ listing: { status: "unplugged", entries: [], hidden: 0, cut: false } });
  }

  private change(more: Partial<Level>): void {
    if (this.level) this.levels = [...this.levels.slice(0, -1), { ...this.level, ...more }];
  }

  /** Whatever was asked for does not matter any more. */
  private forget(): void {
    this.request++;
    this.pending = "";
    this.late = false;
    this.timers.forEach(clearTimeout);
  }

  /** Asks for a folder, which shows as soon as it answers, or says that it is waited for. */
  private load(level: Level): void {
    this.forget();
    const ask = this.request;
    const depth = this.levels.findIndex(({ path }) => path === level.path);
    const before = depth >= 0 ? this.levels.slice(0, depth) : this.levels;
    this.pending = level.path;
    const show = (next: Level) => {
      this.leaping = true; // another list, not the same one that moves
      this.levels = [...before, next];
    };
    this.timers = [setTimeout(() => show({ ...level, listing: undefined }), patience), setTimeout(() => (this.late = true), lateness)];
    void this.call<Listing>("list", level.path)
      .catch((): Listing => ({ status: "failed", entries: [], hidden: 0, cut: false }))
      .then((listing) => {
        if (ask !== this.request) return; // left meanwhile
        this.forget();
        // The focus may have moved since.
        const place = this.level?.path === level.path ? this.level.place : level.place;
        show({ ...level, listing, place });
      });
  }

  /** What shows is still good: it is only replaced by what is newer. */
  private refresh(): void {
    const level = this.level;
    if (!level) return;
    this.forget();
    const ask = this.request;
    void this.call<Listing>("list", level.path).then(
      (listing) => {
        if (ask !== this.request || listing.status === "slow") return;
        this.change({ listing });
        if (!this.photo) this.leavePhoto();
      },
      () => {},
    );
  }

  press(event: Press, direction?: Direction): void {
    if (!this.changing) this.said = "";
    if (this.deletion) this.onquestionkey(event, direction);
    else if (this.options) this.ondoorkey(event, direction);
    else if (this.photo) this.onphotokey(event, direction);
    else if (this.level) this.onfolderkey(event, direction);
    else this.onstartkey(event, direction);
  }

  private onstartkey(event: Press, direction?: Direction): void {
    if (event.key === "Escape") {
      if (event.repeat) return;
      if (this.pending) this.forget();
      else void this.context.backend.closeScreen();
    } else if (direction) {
      const index = moveInGroups(this.startFocused, this.first.groups.map(({ cards }) => cards.length), startColumns(), direction);
      this.startPlace = { id: this.cards[index]?.id ?? "", index };
    } else if (!event.repeat) {
      if (this.start === "failed") this.start = undefined;
      const card = this.cards[this.startFocused];
      if (!card) return void this.look();
      const { id, path, name, letter } = card;
      this.startPlace = { id, index: this.startFocused };
      if (id === phonesId) return void this.context.backend.callModule("files", "phones", { on: !this.context.snapshot().files.phones }).catch(() => {});
      if (path !== this.pending) this.load({ path, name: name + letter, listing: undefined, place: top() });
    }
  }

  private onfolderkey(event: Press, direction?: Direction): void {
    const level = this.level!;
    const ready = this.listing?.status === "ready";
    if (event.key === "Escape") {
      if (!event.repeat) this.up();
    } else if (direction === "right" && (!this.grid || atEndOf(this.focused, this.entries.length, gridColumns()))) {
      if (!ready || event.repeat) return;
      this.option = 0;
      this.options = optionsFor(level.path, this.entries[this.focused], this.explorer.sorts);
    } else if (this.grid && (direction === "left" || direction === "right")) {
      this.leaping = false;
      this.go(moveInGrid(this.focused, this.entries.length, gridColumns(), direction));
    } else if (direction === "up" || direction === "down") {
      this.move(direction, event.repeat);
    } else if (direction || event.repeat || !this.listing) {
      // Left leads nowhere, and a folder that is waited for has nothing to choose.
    } else if (canForget(level.path, this.listing, this.favourites)) {
      void this.mark(level.path, false);
      this.up();
    } else if (this.listing.status === "unplugged") {
      this.forget();
      this.levels = [];
      void this.look();
    } else if (!ready) {
      this.load({ ...level, listing: undefined });
    } else {
      this.choose(this.entries[this.focused]);
    }
  }

  private choose(entry: FileEntry | undefined): void {
    if (!entry) {
      if (this.listing && onlyHidden(this.listing)) this.toggleHidden();
      return;
    }
    // Known again on the way back, wherever it is then.
    this.change({ place: { id: entry.name, index: this.focused } });
    const [action, path] = [actionOf(entry), joined(this.level!.path, entry.name)];
    if (action === "enter") {
      if (path !== this.pending) this.load({ path, name: entry.name, listing: undefined, place: top() });
    } else if (action === "play") {
      void this.play(path, entry.name);
    } else if (action === "view") {
      this.viewing = true;
      this.pressed = Date.now();
      this.tell();
    } else {
      this.option = 0;
      this.options = detailIds;
    }
  }

  /** The player takes a moment to cover the page. */
  private async play(path: string, name: string): Promise<void> {
    const text = filesTextsFor(this.context.t());
    const opening = (this.said = text.opening(shorten(name, 38)));
    const played = await this.context.backend.playFile(path, false).then(() => true, () => false);
    if (this.said !== opening) return;
    if (!played) this.said = text.notPlayed;
    else setTimeout(() => this.said === opening && (this.said = ""), lateness);
  }

  /** Back: gives up what is waited for, else goes up, to the folder that was left. */
  private up(): void {
    if (this.pending && this.pending !== this.level!.path) return this.forget();
    this.forget();
    this.leaping = true;
    this.levels = this.levels.slice(0, -1);
    if (this.level?.listing) this.refresh();
    else if (this.level) this.load(this.level);
    else void this.look();
  }

  private move(direction: "up" | "down", repeat: boolean): void {
    const count = this.entries.length;
    if (count === 0) return;
    const now = Date.now();
    if (!repeat || this.held.direction !== direction || now - this.held.last > heldGap) this.held = { direction, since: now, last: now };
    this.held.last = now;
    const columns = this.grid ? gridColumns() : 1;
    const by = stride(now - this.held.since, count / columns);
    this.leaping = by > 1;
    let index = this.focused;
    for (let i = 0; i < by; i++) index = moveInGrid(index, count, columns, direction);
    this.go(index);
  }

  private go(index: number): void {
    this.change({ place: { id: this.names[index] ?? "", index } });
  }

  /** LB and RB of a controller. */
  turn(by: -1 | 1): void {
    if (this.photo) this.onphotokey({ key: "", repeat: false }, by < 0 ? "left" : "right");
  }

  private onphotokey(event: Press, direction?: Direction): void {
    this.pressed = Date.now();
    if (event.key === "Escape") {
      if (!event.repeat) this.leavePhoto();
      return;
    }
    if (direction === "left" || direction === "right") this.step(direction === "left" ? -1 : 1);
    else if (!direction && !event.repeat) this.sliding = !this.sliding;
    this.tell();
  }

  /** To another photo of the folder, which goes round. */
  private step(by: -1 | 1): void {
    const { photo, photos } = this;
    if (!photo) return;
    const next = photos[(photos.indexOf(photo) + by + photos.length) % photos.length]!;
    this.leaping = true; // the grid is not seen meanwhile
    this.go(this.entries.indexOf(next));
    void this.tellDate();
  }

  private leavePhoto(): void {
    this.viewing = this.sliding = false;
  }

  private tell(): void {
    this.info = true;
    clearTimeout(this.infoTimer);
    this.infoTimer = setTimeout(() => (this.info = false), infoFor);
    void this.tellDate();
  }

  /** Reads when the photo was taken, one at a time: only the one that shows matters. */
  private async tellDate(): Promise<void> {
    if (this.dating) return;
    this.dating = true;
    for (let photo = this.photo; photo && !photo.taken && this.level && this.date.id !== photo.picture; photo = this.photo) {
      const taken = await this.call<number>("taken", joined(this.level.path, photo.name)).catch(() => 0);
      this.date = { id: photo.picture!, taken };
    }
    this.dating = false;
  }

  /** While it plays: shows the next photo after a while. Returns what stops it. */
  run(): () => void {
    void this.photo?.picture; // read here, for each photo to have its own wait
    const timer = setTimeout(() => {
      if (Date.now() - this.pressed >= slideLimit) this.sliding = false;
      else this.step(1);
    }, slideSeconds * 1000);
    return () => clearTimeout(timer);
  }

  pause(): void {
    this.sliding = false;
  }

  /** Asks for the pictures of the folders in sight, one at a time: a disk takes few requests at once. */
  async cover(): Promise<void> {
    if (this.covering) return;
    this.covering = true;
    while (this.uncovered) {
      const folder = this.bare;
      const id = await this.call<string>("cover", folder).catch(() => "");
      this.covers = { ...this.covers, [folder]: id };
    }
    this.covering = false;
  }

  private ondoorkey(event: Press, direction?: Direction): void {
    if (event.key === "Escape" || direction === "left") {
      if (!event.repeat) this.options = undefined;
    } else if (direction) {
      const by = direction === "up" ? -1 : direction === "down" ? 1 : 0;
      this.option = Math.max(0, Math.min(this.options!.length - 1, this.option + by));
    } else if (!event.repeat) {
      const chosen = this.options![this.option]!;
      this.options = undefined;
      if (chosen === "close") return;
      if (chosen === "hidden") return this.toggleHidden();
      if (chosen === "rename" || chosen === "delete") {
        const entry = this.entries[this.focused];
        if (!entry || this.changing) return;
        const path = joined(this.level!.path, entry.name);
        if (chosen === "rename") this.name(path, entry);
        else this.deletion = { path, entry, forever: this.binless(path), focused: 0 };
        return;
      }
      if (chosen === "favourite" || chosen === "here") {
        const { path } = this.level!;
        const wanted = chosen === "here" ? path : joined(path, this.entries[this.focused]!.name);
        return void this.mark(wanted, !isFavourite(wanted, this.favourites));
      }
      this.sort = { by: chosen, reversed: chosen === this.sort.by && !this.sort.reversed };
      this.leaping = true;
      // What the order puts first is what was wanted.
      this.change({ place: top() });
    }
  }

  /** Only disks that stay in the PC have a recycle bin. Windows still tells in the end. */
  private binless(path: string): boolean {
    const drives = this.start && this.start !== "failed" ? this.start.drives : [];
    return drives.find((drive) => letterOf(drive.path) === letterOf(path))?.type !== "fixed";
  }

  private onquestionkey(event: Press, direction?: Direction): void {
    const deletion = this.deletion!;
    if (event.repeat) return;
    if (event.key === "Escape") this.deletion = undefined;
    else if (direction) this.deletion = { ...deletion, focused: direction === "left" || direction === "up" ? 0 : 1 };
    else {
      this.deletion = undefined;
      if (deletion.focused === 1) void this.erase(deletion);
    }
  }

  private async erase({ path, entry, forever }: Deletion): Promise<void> {
    const outcome = await this.alter("delete", { path, forever }, filesTextsFor(this.context.t()).deleting);
    if (outcome === "permanent" && this.open) this.deletion = { path, entry, forever: true, focused: 0 };
    else if (outcome !== "ready") this.said = refusalOf(outcome, this.context.t());
  }

  /** Changes something in the folder that shows, then reads it again. */
  private async alter(method: string, argument: object, doing: string, name = ""): Promise<Outcome> {
    const level = this.level;
    this.changing = true;
    const telling = setTimeout(() => (this.said = doing), patience);
    const outcome = await this.context.backend.callModule<Outcome>("files", method, argument).catch((): Outcome => "failed");
    clearTimeout(telling);
    this.changing = false;
    this.said = "";
    if (outcome === "ready" && level && this.level?.path === level.path) {
      if (name) this.change({ place: { id: name, index: this.focused } });
      this.refresh();
    }
    return outcome;
  }

  private name(path: string, entry: FileEntry): void {
    const { snapshot, setEntry } = this.context;
    const { stem, ending } = parts(entry);
    this.renamed = { path, entry };
    this.problem = "";
    setEntry(new Entry({
      use: "web", // it has capitals and more signs
      keyboard: snapshot().ui.keyboard,
      value: stem,
      maxLength: 240,
      cancel: () => this.leaveName(),
      changing: () => {
        this.problem = "";
        return true;
      },
      submit: (typed) => {
        const value = typed.trim();
        if (value === stem) return this.leaveName();
        if (!this.changing) void this.give(path, value + ending);
      },
    }));
  }

  private async give(path: string, name: string): Promise<void> {
    const outcome = await this.alter("rename", { path, name }, filesTextsFor(this.context.t()).renaming, name);
    if (this.renamed?.path !== path) return;
    if (outcome === "ready") this.leaveName();
    else this.problem = refusalOf(outcome, this.context.t());
  }

  private leaveName(): void {
    this.renamed = undefined;
    this.context.setEntry(undefined);
  }

  /** Adds or removes a favourite. */
  private async mark(path: string, on: boolean): Promise<void> {
    const start = await this.context.backend.callModule<Start>("files", "favourite", { path, on }).catch(() => undefined);
    if (start) this.start = start;
  }

  private toggleHidden(): void {
    this.hidden = !this.hidden;
    if (this.level) this.load(this.level);
  }

  /** The mouse. */
  point(index: number): void {
    if (this.photo) return;
    if (this.deletion) this.deletion = { ...this.deletion, focused: index };
    else if (this.options) this.option = index;
    else if (this.level) this.go(index);
    else this.startPlace = { id: this.cards[index]?.id ?? "", index };
  }
}
