import type { Backend } from "./backend";
import type { Messages } from "./i18n";
import type { Direction } from "./layouts";
import { moveInRow } from "./layouts/grid";
import {
  actionsOf, buildAnswerCard, buildSwitcher, cardsOf, cardStep, corners, firstFocus, freshCard, mostChoices, openAs, paginate, towards,
  type SwitcherFocus,
} from "./multitask";
import { isModule } from "./modules";
import { carryOut } from "./orders";
import { assistantLanguages, playChoice } from "./screens/assistant";
import type { Press } from "./screens/entry.svelte";
import type { Corner, Intent, ModuleId, Snapshot } from "./types";
import type { VoiceView } from "./view";

interface Context {
  backend: Backend;
  snapshot(): Snapshot;
  t(): Messages;
}

/** The list of the open applications. */
export class SwitcherPage {
  private focus = $state<SwitcherFocus>({ card: 0, action: undefined, moving: undefined });
  /** Something else was chosen: the backend is about to change the layer. */
  private leaving = $state(false);
  readonly open = $derived.by(() => this.context.snapshot().stage.layer === "switcher" && !this.leaving);
  readonly view = $derived.by(() => buildSwitcher(this.context.snapshot().stage, this.focus, this.context.t(), this.grouped));

  constructor(private readonly context: Context) {
    if (context.snapshot().stage.layer === "switcher") this.reset();
  }

  private get grouped(): boolean {
    return this.context.snapshot().settings.streamCards === "one";
  }

  /** The list opens. */
  reset(): void {
    this.leaving = false;
    this.focus = { card: firstFocus(this.context.snapshot().stage, this.grouped), action: undefined, moving: undefined };
  }

  /** The list of applications changed: the focus stays on the same one, or near. */
  follow(before: Snapshot): void {
    const open = cardsOf(this.context.snapshot().stage, this.grouped);
    const old = cardsOf(before.stage, before.settings.streamCards === "one");
    const card = Math.min(this.focus.card, old.length);
    const id = old[card]?.id;
    const index = open.findIndex((one) => one.id === id);
    if (this.focus.stream !== undefined) {
      const left = open[index]?.app.streams?.length ?? 0;
      this.focus.stream = left > 1 ? Math.min(this.focus.stream, left - 1) : undefined;
    }
    if (id === undefined) this.focus.card = open.length;
    else if (index >= 0) this.focus.card = index;
    else {
      this.focus.card = Math.min(card, Math.max(0, open.length - 1));
      this.focus.action = this.focus.moving = this.focus.stream = undefined;
    }
  }

  /** With the mouse. */
  point(index: number, row: number): void {
    if (this.focus.moving) return this.move(corners[index]!);
    if (row === 2) return void (this.focus.stream = index);
    this.focus.stream = undefined;
    if (row === 0) this.focus.card = index;
    this.focus.action = row === 0 ? undefined : index;
  }

  press(event: Press, direction?: Direction): void {
    if (this.leaving) return;
    const { backend } = this.context;
    const { stage } = this.context.snapshot();
    const { moving, action } = this.focus;
    const cards = cardsOf(stage, this.grouped);
    const card = Math.min(this.focus.card, cards.length);
    const { app, stream, first } = cards[card] ?? {};
    const actions = actionsOf(cards[card], stage);
    if (this.focus.stream !== undefined && app?.streams) {
      const { streams } = app;
      if (direction === "up" || direction === "down") {
        this.focus.stream = Math.max(0, Math.min(this.focus.stream + (direction === "up" ? -1 : 1), streams.length - 1));
      } else if (direction || event.repeat) {
        // The list goes up and down.
      } else if (event.key === "Escape") this.focus.stream = undefined;
      else {
        const { login } = streams[this.focus.stream]!;
        this.leave(() => backend.stream(login, "full"));
      }
    } else if (moving) {
      if (direction) return this.move(towards(moving, direction));
      if (event.repeat) return;
      if (event.key === "Escape") this.move(this.movedFrom);
      this.focus.moving = undefined;
      this.leave(() => backend.returnToApp());
    } else if (direction === "up") {
      this.focus.action = undefined;
    } else if (direction === "down") {
      if (actions.length > 0) this.focus.action ??= 0;
    } else if (direction) {
      if (action === undefined) this.focus.card = moveInRow(card, cards.length + 1, direction);
      else this.focus.action = moveInRow(action, actions.length, direction);
    } else if (event.repeat) {
      // A press, one choice.
    } else if (event.key === "Escape") {
      this.leave(() => backend.returnToApp());
    } else if (!app) {
      this.leave(() => backend.goHome());
    } else if (action === undefined) {
      if (stream && !first) this.leave(() => backend.stream(stream.login, "full"));
      else this.leave(() => (app.mode === "main" ? backend.returnToApp() : backend.switchTo(app.id)));
    } else {
      const chosen = actions[action];
      if (chosen === "choose") this.focus.stream = 0;
      else if (chosen === "together") this.leave(() => backend.stream((stream ?? app.streams![0]!).login, chosen));
      else if (stream && chosen === "close") void backend.stream(stream.login, "close");
      else if (stream && (chosen === "manage" || chosen === "corner")) this.leave(() => backend.stream(stream.login, chosen));
      else if (chosen === "corner") this.leave(() => backend.putInCorner(app.id));
      else if (chosen === "reduce") this.leave(() => backend.reduce(app.id));
      else if (chosen === "full") this.leave(() => backend.fillScreen(app.id));
      else if (chosen === "close") void backend.closeApp(app.id);
      else if (chosen === "move") this.focus.moving = this.movedFrom = stage.place;
    }
  }

  private movedFrom: Corner = "bottom-right";

  private move(place: Corner): void {
    if (place === this.focus.moving) return;
    this.focus.moving = place;
    void this.context.backend.moveCorner(place);
  }

  /** The live pictures go first: they would stay above everything. */
  private async leave(act: () => Promise<void>): Promise<void> {
    this.leaving = true;
    try {
      await this.context.backend.preview([]);
      await act();
      await new Promise((done) => setTimeout(done, 600)); // for the layer to change
    } finally {
      this.leaving = false; // else nothing would answer
    }
  }
}

/** What follows the microphone: an answer, choices, a countdown. Over an application, it is all there is. */
export class CardPage {
  private memory = $state(freshCard());
  /** Orders being heard or carried out. */
  private working = $state(0);
  private left = $state(false);
  private readonly over = $derived.by(() => this.context.snapshot().stage.layer === "card");
  private readonly shown = $derived.by(() => buildAnswerCard(this.context.snapshot(), this.memory, this.context.t()));
  readonly view = $derived.by((): VoiceView | undefined => {
    const { stage, voice, noise } = this.context.snapshot();
    if (noise?.status) return undefined; // it has its own
    if (stage.layer === "app" || stage.layer === "switcher" || voice.status || voice.code) return undefined;
    if (this.shown || !this.over || !this.working || this.left) return this.shown;
    // Between the microphone and what was understood, the panel must not blink.
    const t = this.context.t();
    return { title: t.voice.transcribing, text: "", busy: true, level: 0, actions: [{ button: t.back, label: t.cancel }] };
  });

  constructor(private readonly context: Context & {
    ask(text: string): Promise<void>;
    searchTwitch(text: string): Promise<void>;
    openModule(id: ModuleId, number: number): Promise<void>;
    discover(): Promise<void>;
  }) {
    // Not the view itself, that every snapshot makes again.
    const key = $derived(this.view?.key);
    const time = $derived(this.view?.leaves);
    $effect(() => {
      if (!key || !time) return;
      const timer = setTimeout(() => this.leave(), time);
      return () => clearTimeout(timer);
    });
    const failed = $derived(this.over && Boolean(context.snapshot().voice.code));
    $effect(() => {
      if (!failed) return;
      const timer = setTimeout(() => void context.backend.closeVoice(false), 6000);
      return () => clearTimeout(timer);
    });
    // The notice of the sleep timer is over the application too.
    const idle = $derived(!this.view && !this.working && !context.snapshot().voice.status && !failed && !context.snapshot().sleep.warning && !context.snapshot().noise?.status);
    // After a countdown, the application it opens takes some time to show.
    const opening = $derived(context.snapshot().stage.pending?.action === "open" || context.snapshot().stage.pending?.action === "play");
    let patience = 2000;
    $effect(() => {
      if (!this.over) {
        this.left = false;
        patience = 2000;
      } else if (!idle) {
        patience = opening ? 3000 : 400;
      } else {
        const timer = setTimeout(() => this.leave(), patience);
        return () => clearTimeout(timer);
      }
      return undefined;
    });
  }

  /** The user speaks again: what was shown is over. */
  reset(): void {
    this.left = false;
    this.memory = freshCard(this.context.snapshot().stage.undo?.id);
  }

  /** The assistant started to answer. */
  answering(): void {
    this.memory.fresh = true;
  }

  /** Keeps the card while something is being understood. */
  async during(work: () => Promise<void>): Promise<void> {
    this.working++;
    try {
      await work();
    } finally {
      this.working--;
    }
  }

  /** Over an application, nothing leaves it at once. */
  async obey(intent: Intent): Promise<void> {
    const { kind, app, text, number } = intent;
    const { backend } = this.context;
    await backend.closeVoice(false);
    const outcome = await carryOut(backend, intent);
    if (outcome === "quiet") return this.leave();
    if (outcome === "nothing") return this.cannot();
    if (isModule(kind)) return this.context.openModule(kind, number);
    switch (kind) {
      case "back":
        return this.leave();
      case "discover":
        return this.context.discover();
      case "home":
        return backend.goHome();
      case "open":
        return backend.soon("open", app);
      case "corner":
      case "close":
        return this.arrange(kind, app);
      case "twitch_search":
        return this.context.searchTwitch(text);
      case "sleep_timer":
      case "sleep_cancel":
        return this.sleep(kind, number);
      case "ask":
        return this.ask(text);
    }
  }

  /** A spoken sleep timer, which is said so that it can be refused. */
  async sleep(kind: "sleep_timer" | "sleep_cancel", minutes: number): Promise<void> {
    const { sleep } = this.context.t();
    const set = kind === "sleep_timer";
    await this.context.backend.setSleepTimer(set ? minutes : 0);
    this.memory.notice = set ? sleep.set(minutes) : sleep.cancelled;
  }

  cannot(): void {
    this.memory.notice = this.context.t().multitask.cannot;
  }

  async arrange(kind: "corner" | "close", app: string): Promise<void> {
    const { apps, stage } = this.context.snapshot();
    const open = openAs(stage, app);
    if (open?.music && kind === "corner") return this.cannot();
    if (open) return kind === "corner" ? this.context.backend.putInCorner(open.id) : this.context.backend.soon("close", open.id);
    this.memory.notice = this.context.t().multitask.notOpen(apps.find(({ id }) => id === app)?.name ?? app);
  }

  /** Whether the key was for the card. On the home screen, only Back can be. */
  press(event: Press, direction?: Direction): boolean {
    const { backend } = this.context;
    const snapshot = this.context.snapshot();
    const { memory } = this;
    const [ok, back] = [event.key === "Enter", event.key === "Escape"];
    const step = this.view ? cardStep(snapshot, memory, this.context.t()) : "";
    if (!this.over && (!back || !step)) return false;
    if (event.repeat && !direction) return true;
    if (step === "pending") {
      if (back) void backend.cancelPending().then(() => this.leave());
    } else if (step === "undo") {
      if (back) void backend.undo();
    } else if (step === "starting") {
      if (!back) return true;
      void backend.cancel();
      this.leave();
    } else if (back) {
      void backend.stopAnswer(); // or only its voice, when it is complete
      this.leave();
    } else if (step === "choices") {
      const choices = snapshot.assistant.choices.slice(0, mostChoices);
      if (direction) memory.picked = moveInRow(memory.picked, choices.length, direction);
      const choice = choices[memory.picked];
      if (!ok || !choice) return true;
      memory.chosen = choice.source;
      void this.during(() => playChoice(backend, choice));
    } else if (step === "answer" && ok) {
      const last = paginate(snapshot.assistant.turns.at(-1)!.answer).length - 1;
      if (memory.page < last) memory.page++;
      else if (memory.kept && !snapshot.assistant.busy) return this.leave(), true;
      memory.kept = true;
    } else if (ok && (step === "notice" || step === "problem")) {
      this.leave();
    }
    return true;
  }

  point(index: number): void {
    this.memory.picked = index;
  }

  private async ask(text: string): Promise<void> {
    this.memory = { ...freshCard(this.memory.seen), question: text };
    try {
      await this.context.ask(text);
    } catch {
      const { ui } = this.context.snapshot();
      this.memory.notice = (assistantLanguages[ui.language] ?? assistantLanguages["fr"]!).problems.failed().title;
    }
  }

  /** Nothing is left to show: back to the application, once. */
  private leave(): void {
    this.memory = freshCard(this.context.snapshot().stage.undo?.id);
    if (!this.over || this.left) return;
    this.left = true;
    void this.context.backend.returnToApp();
  }
}
