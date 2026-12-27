import type { Backend } from "../backend";
import { newApp, nameOf } from "../desktop/apps";
import type { Models, Remote } from "../desktop/backend";
import { absent } from "../desktop/models";
import type { Messages } from "../i18n";
import type { Start } from "../modules/files/types";
import type { KeyboardView, Question, Snapshot } from "../types";
import { buildEntry } from "./build";
import { Entry, type EntryOptions } from "./entry.svelte";
import {
  appPageRows, appRows, hues, keyRows, lastOf, modelRows, nearestHue, noProgram, photoRows, pickRows, programId, programRows, startPickRows, startRows,
  type BootsRefusal, type Download, type PcId, type PcPage, type PcRow, type PcState, type Program, type Read, type Refusal, type SecretRefusal, type Want,
} from "./settingsPc";

interface Context {
  backend: Backend;
  snapshot(): Snapshot;
  t(): Messages;
  /** Goes down to a page, on that line. */
  open(page: PcPage, at?: string): void;
  /** Goes up from the one that shows. */
  leave(): void;
  /** Goes up to where a file was wanted, however deep the picker went. */
  leavePicker(): void;
}

/** What is asked before a change, and what to do then. */
interface Asked extends Omit<Question, "focused"> {
  focused: number;
  yes(): unknown;
}

const engineOf = (id: PcId): Remote => (id === "groqKey" ? "groq" : "claude");
const youTubeId = /^[A-Za-z0-9_-]{1,128}\.apps\.googleusercontent\.com$/;
const modelName = /^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$/;
/** The whole path of a file or of a folder, of a disk or of the network. */
const wholePath = /^([a-z]:\\|\\\\[^\\]+\\[^\\]+)/i;

/**
 * What the window of the PC, "Configurer TiviLauncher", does as well: it is asked to Go
 * when the settings open, and again after each change.
 */
export class PcSettings {
  state = $state.raw<PcState>();
  /** The line that is being changed. */
  doing = $state("");
  /** Why the last change was refused, for the line that asked for it. */
  failed = $state.raw({ id: "", reason: "" });
  asking = $state.raw<Asked>();
  entry = $state.raw<Entry>();
  private typed = $state.raw({ title: "", placeholder: "", message: "", alert: false });
  /** An application that the arrows carry, and the order so far. */
  moving = $state.raw<{ id: string; order: string[] }>();
  private models = $state.raw<Models>();
  private download = $state.raw<Download>();
  private stopDownload = (): void => {};
  private start = $state.raw<Start | "loading" | "failed">("loading");
  /** The folders that the picker has read, by path. */
  private folders = $state.raw<Record<string, Read>>({});
  /** With its hidden folders. */
  private hidden = $state(false);
  /** What to do with what the picker gives. */
  private chosen: (path: string) => void = () => {};

  constructor(private readonly context: Context) {}

  private get api() {
    return this.context.backend.pc;
  }

  private get words() {
    return this.context.t().settings.menu.pc;
  }

  /** The settings open, or something has changed. */
  async read(): Promise<void> {
    try {
      this.state = await this.api.read();
    } catch {
      // The rest of the settings goes on without them.
    }
  }

  /** What waits for an answer, "Cancel" first. */
  get question(): Question | undefined {
    if (!this.asking) return undefined;
    const { title, text, answers, focused } = this.asking;
    return { title, text, answers, focused };
  }

  /** Nothing asked nor typed any more. */
  reset(): void {
    this.asking = this.entry = this.moving = undefined;
    this.failed = { id: "", reason: "" };
  }

  title(page: PcPage): string {
    const { labels, pick } = this.words;
    const t = this.context.t();
    switch (page.page) {
      case "app":
        return this.app(page.id)?.name ?? "";
      case "hue":
        return this.words.appsPage.hue;
      case "program":
        return nameOf(page.of.exe);
      case "key":
        return labels[`${page.engine}Key`];
      case "model":
        return t.settings.model;
      case "pick":
        return page.path ? lastOf(page.path) : pick[page.want];
      default:
        return labels[page.page];
    }
  }

  rows(page: PcPage): PcRow[] {
    const { state, context, moving } = this;
    const t = context.t();
    if (page.page === "pick") {
      return page.path ? pickRows(this.folders[page.path] ?? "loading", page.want, this.hidden, t) : startPickRows(this.start, page.want, t);
    }
    if (page.page === "model") return modelRows(this.models, context.snapshot().assistant.model, this.download, t);
    if (!state) return [{ id: "state", label: this.words.busy, value: "", disabled: true }];
    switch (page.page) {
      case "apps":
        return appRows(state, moving, context.snapshot(), t);
      case "app":
        return appPageRows(state, page.id, context.snapshot(), t);
      case "start":
        return startRows(state, t);
      case "program":
        return programRows(page.of, t);
      case "photos":
        return photoRows(state, t);
      case "key":
        return keyRows(state.keys[page.engine], page.engine, t);
      case "hue":
        return hues.map((hue, i) => ({ id: String(hue), label: this.words.hues[i]!, value: "", used: hue === nearestHue(this.app(page.id)?.hue ?? 0) }));
    }
  }

  private app(id: string) {
    return this.state?.apps.find((app) => app.id === id);
  }

  /** OK on an option of a page that is not one of these. */
  enter(id: PcId): void {
    const { words, context, state } = this;
    const t = context.t();
    switch (id) {
      case "apps":
      case "start":
      case "photos":
        return context.open({ page: id });
      case "repair":
      case "reset":
        return this.ask(words.resetAsk, () => this.change(id, this.api.reset));
      case "restart":
        return this.askRestart();
      case "uninstall":
        return this.ask({ title: t.desktop.config.uninstallTitle, ...words.uninstallAsk }, () => this.uninstall());
      case "groqKey":
      case "claudeKey": {
        const engine = engineOf(id);
        return state?.keys[engine] ? context.open({ page: "key", engine }) : this.typeKey(engine);
      }
      case "ownYouTube":
        return this.typeYouTube();
      case "forgetYouTube":
        return this.ask(words.youTubeAsk, () => this.change(id, async () => ((await this.api.forgetYouTube()) ? "" : "failed"), true));
      case "ownTwitch":
        return this.typeTwitch();
      case "phoneFiles":
        return void this.change(id, async () => (await context.backend.callModule("files", "phones", { on: !context.snapshot().files.phones }), ""));
    }
  }

  /** OK on a line of one of these pages. */
  press(page: PcPage, row: PcRow): void {
    if (row.disabled || this.doing) return;
    this.failed = { id: "", reason: "" };
    switch (page.page) {
      case "apps":
        return row.id === "add" ? this.pick("program", (exe) => this.addApp(exe)) : this.context.open({ page: "app", id: row.id });
      case "app":
        return this.pressApp(page.id, row.id);
      case "hue":
        return void this.change("hue", () => this.api.changeApp(page.id, "hue", row.id)).then((ok) => ok && this.context.leave());
      case "start":
        return this.pressStart(row.id);
      case "program":
        return this.pressProgram(page.of, row.id);
      case "photos":
        return this.pressPhotos(row);
      case "key":
        if (row.id === "enter") return this.typeKey(page.engine);
        return this.ask(this.words.keyPage.forgetAsk, async () => {
          if (await this.change("forget", async () => ((await this.api.forgetKey(page.engine)) ? "" : "failed"))) this.context.leave();
        });
      case "model":
        return this.pressModel(row.id);
      case "pick":
        return this.pressPick(page, row.id);
    }
  }

  // --- Applications

  private addApp(exe: string): void {
    const app = newApp(exe, this.state?.apps ?? []);
    void this.change("add", () => this.api.addApp(app)).then((ok) => {
      if (ok) this.context.open({ page: "app", id: this.state?.apps.findLast((other) => other.exe === exe)?.id ?? app.id });
    });
  }

  private pressApp(id: string, line: string): void {
    const app = this.app(id);
    if (!app) return;
    const { appsPage } = this.words;
    const set = (field: "name" | "exe" | "args") => (value: string) => this.change(line, () => this.api.changeApp(id, field, value));
    switch (line) {
      case "shown": {
        const { settings } = this.context.snapshot();
        const hidden = settings.apps.find((other) => other.id === id)?.hidden ?? app.hidden;
        const last = !hidden && settings.apps.filter((other) => !other.hidden).length === 1;
        return void this.change(line, async () => (last ? "last" : this.context.backend.setAppHidden(id, !hidden).then((): Refusal => "", (): Refusal => "unsaved")));
      }
      // In the list, where the others show.
      case "move":
        this.moving = { id, order: this.state!.apps.map((other) => other.id) };
        return this.context.leave();
      case "hue":
        return this.context.open({ page: "hue", id }, String(nearestHue(app.hue)));
      case "name":
        return this.type({ use: "web", value: app.name, maxLength: 40 }, { title: appsPage.name, placeholder: appsPage.name, message: appsPage.nameHelp }, async (name) => name.trim() !== "" && set("name")(name));
      case "exe":
        return this.pick("program", (exe) => void set("exe")(exe));
      case "args":
        return this.typeArgs(app.args, set("args"));
      case "remove":
        return this.ask({ ...appsPage.removeAsk, title: appsPage.removeAsk.title(app.name) }, async () => {
          if (await this.change(line, () => this.api.removeApp(id))) this.context.leave();
        });
    }
  }

  private typeArgs(value: string, save: (args: string) => Promise<boolean>): void {
    const { args, argsHelp } = this.words.appsPage;
    this.type({ use: "path", value, exact: true, maxLength: 1000 }, { title: args, placeholder: "--fullscreen", message: argsHelp }, save);
  }

  carry(by: -1 | 1): void {
    const { id, order } = this.moving!;
    const from = order.indexOf(id);
    const to = Math.max(0, Math.min(order.length - 1, from + by));
    this.moving = { id, order: order.with(from, order[to]!).with(to, id) };
  }

  async drop(): Promise<void> {
    const { id, order } = this.moving!;
    await this.change(id, () => this.api.sortApps(order));
    this.moving = undefined;
  }

  // --- Startup

  private pressStart(line: string): void {
    const { startup, boots } = this.state!;
    const { bootsAsk, desktopAsk } = this.words.startPage;
    const { bootsConfirm, bootsErrors } = this.context.t().desktop.config;
    if (line === "boots") {
      const asked = boots ? desktopAsk : { ...bootsAsk, text: bootsConfirm };
      return this.ask(asked, () => this.change(line, () => this.api.setBoots(!boots), false, (reason: BootsRefusal) => (reason ? bootsErrors[reason] : "")));
    }
    if (line === "add") return this.pick("program", (exe) => void this.change(line, () => this.api.changeStartup(noProgram, { exe, args: "" })));
    const program = startup.find((other) => programId(other) === line);
    if (program) this.context.open({ page: "program", of: program });
  }

  private pressProgram(of: Program, line: string): void {
    const { removeAsk } = this.words.startPage;
    const set = async (to: Program) => {
      const ok = await this.change(line, () => this.api.changeStartup(of, to));
      if (ok) {
        this.context.leave();
        if (to.exe) this.context.open({ page: "program", of: to });
      }
      return ok;
    };
    if (line === "exe") this.pick("program", (exe) => void set({ ...of, exe }));
    else if (line === "args") this.typeArgs(of.args, (args) => set({ ...of, args: args.trim() }));
    else this.ask({ ...removeAsk, title: removeAsk.title(nameOf(of.exe)) }, () => set(noProgram));
  }

  // --- Photos

  private pressPhotos({ id, label }: PcRow): void {
    const { removeAsk } = this.words.photosPage;
    if (id === "add") return this.pick("folder", (path) => void this.change(id, () => this.api.changePhotoFolder("", path), true));
    this.ask({ ...removeAsk, title: removeAsk.title(label) }, () => this.change(id, () => this.api.changePhotoFolder(id, ""), true));
  }

  // --- Keys and identifiers

  private typeKey(engine: Remote): void {
    const { labels, type } = this.words;
    this.type({ use: "secret", maxLength: 512 }, { title: labels[`${engine}Key`], ...type.key }, async (key) => {
      const refused = await this.api.saveKey(engine, key.trim());
      return this.told(refused, this.context.t().desktop.config.keyErrors);
    });
  }

  private typeYouTube(): void {
    const { type } = this.words;
    const { youtubeErrors } = this.context.t().desktop.config;
    this.type({ use: "address" }, type.id, async (typed) => {
      const id = typed.trim();
      if (!youTubeId.test(id)) return this.told("invalid", youtubeErrors);
      this.type({ use: "secret", maxLength: 128 }, type.secret, async (secret) => {
        const ok = this.told(await this.api.saveYouTube(id, secret.trim()), youtubeErrors);
        if (ok) this.askRestart();
        return ok;
      });
      return undefined;
    });
  }

  private typeTwitch(): void {
    const { labels, type } = this.words;
    const { clientId } = this.context.t().desktop.config.refused;
    this.type({ use: "address", value: this.state?.clientId ?? "", maxLength: 64 }, { title: labels.ownTwitch, ...type.twitch }, async (id) => {
      if (id.trim() === this.state?.clientId) return true;
      const ok = this.told(await this.api.setTwitchClient(id.trim()), { ...this.words.refusals, invalid: clientId });
      if (ok) this.askRestart();
      return ok;
    });
  }

  /** Says why on the keyboard. Nothing that was typed is lost. */
  private told<R extends string>(refused: "" | R, reasons: Record<R, string>): boolean {
    if (refused) this.typed = { ...this.typed, message: reasons[refused], alert: true };
    return !refused;
  }

  // --- Models of the assistant

  /** A page is about to show. */
  opened(page: PcPage): void {
    if (page.page === "model") void this.api.models().then((models) => (this.models = models), () => (this.models = { ollama: [], claude: [], groq: [], downloaded: null, code: "failed" }));
    if (page.page !== "pick") return;
    if (page.path) return this.readFolder(page.path);
    this.folders = {};
    this.hidden = false;
    this.start = "loading";
    void this.context.backend.callModule<Start>("files", "start", {}).then((start) => (this.start = start), () => (this.start = "failed"));
  }

  private pressModel(name: string): void {
    const { modelPage } = this.words;
    if (name === "getting") return this.stopDownload();
    if (name === "other") {
      return this.type({ use: "address" }, { title: modelPage.other, placeholder: "qwen3.5:4b", message: modelPage.otherHelp }, async (typed) => {
        const model = typed.trim();
        if (!modelName.test(model)) return this.told("invalid", { invalid: modelPage.invalid });
        this.entry = undefined;
        this.pressModel(model);
        return undefined;
      });
    }
    if (!this.models || !absent(this.models, name)) return void this.use(name);
    if (this.download) return;
    const gb = this.models.ollama.find(({ id }) => id === name)?.gb;
    const { title, text, yes } = modelPage.getAsk;
    this.ask({ title: title(name), text: text(gb ? modelPage.size(gb) : ""), yes }, () => void this.get(name));
  }

  private use(model: string): Promise<boolean> {
    return this.change(model, async () => (await this.context.backend.setOption("model", model), ""));
  }

  private async get(model: string): Promise<void> {
    let stopped = false;
    this.download = { model, percent: 0 };
    const { done, stop } = this.api.download(model);
    this.stopDownload = () => {
      stopped = true;
      stop();
    };
    const timer = setInterval(() => void this.api.progress().then((percent) => this.download && (this.download = { model, percent }), () => {}), 1000);
    const got = await done.catch(() => false);
    clearInterval(timer);
    this.download = undefined;
    this.models = await this.api.models().catch(() => this.models);
    // Another engine may have been chosen meanwhile.
    if (got && this.context.snapshot().settings.engine === "ollama") await this.use(model);
    else if (!got && !stopped) this.failed = { id: model, reason: this.words.modelPage.failed };
  }

  // --- Choosing a file

  private pick(want: Want, chosen: (path: string) => void): void {
    this.chosen = chosen;
    this.context.open({ page: "pick", want, path: "" });
  }

  private readFolder(path: string): void {
    this.folders = { ...this.folders, [path]: "loading" };
    void this.context.backend.callModule<Read>("files", "list", { path, hidden: this.hidden }).then(
      (read) => (this.folders = { ...this.folders, [path]: read }),
      () => (this.folders = { ...this.folders, [path]: "failed" }),
    );
  }

  private pressPick({ want, path }: Extract<PcPage, { page: "pick" }>, line: string): void {
    const inside = (name: string) => `${path.replace(/\\$/, "")}\\${name}`;
    if (!path) return line === "type" ? this.typePath(want) : this.context.open({ page: "pick", want, path: line });
    if (line === "here") return this.take(path);
    if (line === "hidden") {
      this.hidden = true;
      return this.readFolder(path);
    }
    const name = line.slice(line.indexOf(" ") + 1);
    if (line.startsWith("in ")) this.context.open({ page: "pick", want, path: inside(name) });
    else this.take(inside(name));
  }

  private take(path: string): void {
    this.context.leavePicker();
    this.chosen(path);
  }

  private typePath(want: Want): void {
    const { path, exe, pathInvalid, exeInvalid } = this.words.type;
    this.type({ use: "path", exact: true, maxLength: 260 }, want === "folder" ? path : exe, async (typed) => {
      const chosen = typed.trim().replace(/^"|"$/g, "");
      if (!wholePath.test(chosen) || (want === "program" && !/\.exe$/i.test(chosen))) return this.told("invalid", { invalid: want === "folder" ? pathInvalid : exeInvalid });
      this.entry = undefined;
      this.take(chosen);
      return undefined;
    });
  }

  // --- What all of them share

  ask({ title, text, yes, later }: { title: string; text: string; yes: string; later?: string }, act: () => unknown): void {
    this.asking = { title, text, answers: [later ?? this.context.t().cancel, yes], focused: 0, yes: act };
  }

  answer(yes: boolean): void {
    const { asking } = this;
    this.asking = undefined;
    if (yes) void asking?.yes();
  }

  private askRestart(): void {
    this.ask(this.words.restartAsk, () => this.api.restart());
  }

  private async uninstall(): Promise<void> {
    const { uninstallErrors } = this.context.t().desktop.config;
    await this.change("uninstall", this.api.uninstall, false, (result) => (result === "done" ? "" : uninstallErrors[result]));
  }

  /**
   * Makes a change, then reads the settings again. Tells whether it was done; the line
   * says why it was not. restarts: it only applies later, which is asked at once.
   */
  private async change<R extends string = Refusal | SecretRefusal>(id: string, act: () => Promise<R>, restarts = false, reasonOf?: (answer: R) => string): Promise<boolean> {
    this.doing = id;
    this.failed = { id: "", reason: "" };
    const { refusals } = this.words;
    let reason: string;
    try {
      const answer = await act();
      reason = reasonOf ? reasonOf(answer) : answer ? ((refusals as Record<string, string>)[answer] ?? this.context.t().settings.menu.reasons.failed) : "";
    } catch {
      reason = this.context.t().settings.menu.reasons.failed;
    }
    await this.read();
    this.doing = "";
    this.failed = { id: reason && id, reason };
    if (!reason && restarts) this.askRestart();
    return !reason;
  }

  /** save returns whether it was, or nothing when another line follows. */
  private type(options: Omit<EntryOptions, "submit" | "cancel" | "keyboard">, says: { title: string; placeholder: string; message: string }, save: (value: string) => Promise<boolean | undefined>): void {
    let busy = false;
    this.typed = { ...says, alert: false };
    const entry: Entry = new Entry({
      ...options,
      keyboard: this.context.snapshot().ui.keyboard,
      cancel: () => (this.entry = undefined),
      changing: () => {
        if (busy) return false;
        this.typed = { ...says, alert: false };
        return true;
      },
      submit: (value) => {
        if (busy) return;
        busy = true;
        void save(value).then(
          async (done) => {
            if (done === undefined) return;
            // A change that was refused is told on its line.
            if (this.entry === entry && (done || !this.typed.alert)) this.entry = undefined;
            if (done) await this.read();
          },
          () => (this.typed = { ...says, message: this.context.t().settings.menu.reasons.failed, alert: true }),
        ).finally(() => (busy = false));
      },
    });
    this.entry = entry;
  }

  keyboard(): KeyboardView {
    const view = buildEntry(this.entry, this.context.t());
    // Only the last sign of a key shows, to check it while it is typed.
    const value = this.entry?.secret ? "•".repeat(Math.max(0, view.value.length - 1)) + view.value.slice(-1) : view.value;
    return { ...view, value, hue: 250, ...this.typed };
  }
}
