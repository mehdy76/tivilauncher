<script lang="ts">
  import { untrack } from "svelte";
  import { arrange, Hold, moveTo } from "./arrange";
  import { carryOut } from "./orders";
  import { buildNoise, buildNoiseNotice } from "./noise";
  import NoiseShow from "./NoiseShow.svelte";
  import { Evening, sunsetOf } from "./evening";
  import type { Backend } from "./backend";
  import EnginePanel from "./EnginePanel.svelte";
  import Discover from "./Discover.svelte";
  import { HomePage } from "./home.svelte";
  import { languages, messagesFor } from "./i18n";
  import { keyNamed } from "./input/buttons";
  import { device } from "./input/device.svelte";
  import { arrowsOf, padKeys, turnOf } from "./input/pad";
  import { applyMotion } from "./motion.svelte";
  import { isModule, moduleOf, modules } from "./modules";
  import type { ModulePage } from "./modules/module";
  import PowerMenu from "./PowerMenu.svelte";
  import TileMenu from "./TileMenu.svelte";
  import { layoutFor, layoutNames, type Direction } from "./layouts";
  import { locate, moveInGrid, moveInRow, type Place } from "./layouts/grid";
  import { buildEngine, buildJellyfin, buildNote, buildPhone, buildQuestion, otherAddress, phoneAddresses, buildServer, buildTwitch, buildUpdating, buildYouTube, factsOf, isInstallable, type Choices, type ServerState } from "./screens/build";
  import { buildAssistant, freshPage, isNewExchange, moveAssistant, playChoice } from "./screens/assistant";
  import Browser from "./screens/Browser.svelte";
  import { BrowserPage } from "./screens/browserPage.svelte";
  import Assistant from "./screens/Assistant.svelte";
  import { buildOpening } from "./screens/discover";
  import { isConnection } from "./screens/connections";
  import { ConnectionsPage } from "./screens/connectionsPage.svelte";
  import Keyboard from "./screens/Keyboard.svelte";
  import Feeds from "./screens/Feeds.svelte";
  import { FeedsPage } from "./screens/feedsPage.svelte";
  import { NewsPage } from "./screens/newsPage.svelte";
  import News from "./screens/News.svelte";
  import { newsTextsFor } from "./screens/news.texts";
  import { buildCast, isCast } from "./screens/cast";
  import KeysLine from "./KeysLine.svelte";
  import Music from "./music/Music.svelte";
  import { MusicPage } from "./music/musicPage.svelte";
  import Radio from "./radio/Radio.svelte";
  import UpdateLine from "./UpdateLine.svelte";
  import UpdateNote from "./UpdateNote.svelte";
  import { note } from "./newVersion.svelte";
  import RadioLine from "./radio/RadioLine.svelte";
  import { RadioPage } from "./radio/radioPage.svelte";
  import { CardPage, SwitcherPage } from "./multitask.svelte";
  import { listedOverPage, openAs } from "./multitask";
  import Switcher from "./Switcher.svelte";
  import { Entry, type Press } from "./screens/entry.svelte";
  import { keyboardNames } from "./screens/keyboard";
  import Pointer from "./Pointer.svelte";
  import { blocked, phaseAt, saverData } from "./saver/idle";
  import { drawnNames, saverOf } from "./saver/options";
  import Saver from "./saver/Saver.svelte";
  import { trial } from "./saver/trial.svelte";
  import Screen from "./screens/Screen.svelte";
  import Settings from "./screens/Settings.svelte";
  import SettingsMenu from "./screens/SettingsMenu.svelte";
  import { pathTo } from "./screens/settings";
  import { SettingsPage } from "./screens/settingsPage.svelte";
  import { settingsForPhone } from "./screens/settingsPhone";
  import ShelfScreen from "./screens/Shelf.svelte";
  import Stats from "./screens/Stats.svelte";
  import { volumeLook } from "./themes/volume";
  import { StatsPage } from "./screens/statsPage.svelte";
  import { streamColumns, TwitchPages } from "./screens/twitch/pages.svelte";
  import { twitchTextsFor } from "./screens/twitch/texts";
  import { buildPages, neededSide } from "./screens/twitch/view";
  import TwitchScreens from "./screens/twitch/TwitchScreens.svelte";
  import { buildYouTubeChannel, type OpenChannel } from "./screens/youtube";
  import YouTubeChannel from "./screens/YouTubeChannel.svelte";
  import Tabs from "./Tabs.svelte";
  import TabSlide from "./TabSlide.svelte";
  import { applyScale } from "./scale.svelte";
  import { applyHighlight, applyTheme, themeNames } from "./themes";
  import type { AppSnapshot, CastId, Intent, ModuleId, Shelf, Snapshot } from "./types";
  import VoicePanel from "./VoicePanel.svelte";
  import { buildCastNotice, buildConfirmation, buildMenu, buildPowerMenu, buildSleepNotice, buildTileMenu, buildTimerMenu, buildView, buildVoice, menuActions, menuColumns, moveInRows, needsConfirmation, powerActions, powerColumns, timerColumns, timerMinutes, withRight } from "./view";

  const directions: Record<string, Direction> = {
    ArrowLeft: "left",
    ArrowRight: "right",
    ArrowUp: "up",
    ArrowDown: "down",
  };
  /** Keys of a real keyboard that mean the same as those of the remote. */
  const aliases: Record<string, string> = { Backspace: "Escape", BrowserBack: "Escape", " ": "Enter" };
  const menuKeys = ["F10", "ContextMenu", "m", "M"];

  const choices: Choices = {
    language: Object.fromEntries(Object.entries(languages).map(([id, { name }]) => [id, name])),
    theme: themeNames,
    layout: layoutNames,
    keyboard: keyboardNames,
  };

  let { backend, initial }: { backend: Backend; initial: Snapshot } = $props();

  // Only the first value matters: later ones arrive through onChange.
  // svelte-ignore state_referenced_locally
  let snapshot = $state.raw(initial);
  // svelte-ignore state_referenced_locally
  device.follow(initial.device);
  let homeFocused = $state(0);
  // An application may have been hidden.
  const focused = $derived(Math.min(homeFocused, snapshot.apps.length - 1));
  const hold = new Hold();
  let tileMenu = $state(false);
  let tileFocused = $state(0);
  let moving = $state(false);
  /** Where the focus was before the move. */
  let movedFrom = 0;
  /** Of the applications, until Go has saved it. */
  let order = $state.raw<string[]>();
  const apps = $derived(arrange(snapshot.apps, order));
  const start = (): Place => ({ id: "", index: 0 });
  /** The one on screen, or the last one that was. */
  // svelte-ignore state_referenced_locally
  let shelf = $state<Shelf>(initial.screen === "youtube" ? "youtube" : "jellyfin");
  const shelves = $state({
    jellyfin: { items: [start(), start()], row: 0 },
    youtube: { items: [start(), start(), start()], row: 0 },
  });
  /** Kept while its page slides away. */
  let channel = $state.raw<OpenChannel>();
  let channelOpen = $state(false);
  let channelIndex = $state(0);
  /** Answer that has the focus, while disconnecting the phones waits for one. */
  let forgetting = $state<number>();
  /** Network card that has the focus on the screen of the phones. */
  let phoneCard = $state("");
  let serverState = $state<ServerState>("");
  /** The screen that is under the applications: it comes from below, and leaves there. */
  let beneath = $state("");
  /** Asked for with Down, until it shows. */
  let descending = "";
  /** An option of the settings opened the screen: Back returns to its line. */
  let fromSettings = $state(false);
  /** The line being typed, whatever it is for. A page that reloads finds it again. */
  // svelte-ignore state_referenced_locally
  let entry = $state.raw(entryFor(initial));
  // svelte-ignore state_referenced_locally
  const pages = new TwitchPages({
    api: backend.twitch,
    playing: () => snapshot.stage.open.some(({ id }) => id === "twitch-player"),
    adding: () => snapshot.twitch.adding,
    replacing: () => snapshot.twitch.replacing,
    leaving: () => snapshot.twitch.leaving,
    shown: () => snapshot.stage.open.find(({ id }) => id === "twitch-player")?.streams?.map(({ login }) => login) ?? [],
    keyboard: () => snapshot.ui.keyboard,
    dictate,
    home: () => void (snapshot.twitch.leaving ? backend.closeApp("twitch-player") : snapshot.twitch.adding ? backend.returnToApp() : backend.closeScreen()),
    above: ascend,
    // Opening the screen again asks for a code.
    signIn: () => void backend.closeScreen().then(() => backend.signOut("twitch")).then(() => backend.show("twitch")),
  });
  // svelte-ignore state_referenced_locally
  pages.follow(initial.twitch.items);
  /** What to look for once Twitch is open. */
  let spokenSearch = "";
  /** How many exchanges before the latest one the assistant shows. */
  let exchange = $state(0);
  /** Focus and fate of the choices of the latest one. */
  let answered = $state(freshPage());
  // svelte-ignore state_referenced_locally
  const context = { backend, snapshot: () => snapshot, t: () => t, now: () => now };
  const home = new HomePage({ ...context, firstApplication: () => (homeFocused = 0), openEntry, layout: () => layout, room: () => discoverHome });
  const switcher = new SwitcherPage(context);
  const card = new CardPage({ ...context, ask, searchTwitch, openModule, discover });
  const stats = new StatsPage(context);
  const newsPage = new NewsPage(context);
  const radio = new RadioPage(context);
  const music = new MusicPage(context);
  const feedsPage = new FeedsPage({ ...context, entry: () => entry, setEntry: (next) => (entry = next), dictate });
  const connectionsPage = new ConnectionsPage({ ...context, entry: () => entry, setEntry: (next) => (entry = next) });
  // svelte-ignore state_referenced_locally
  connectionsPage.follow(initial);
  const browserPage = new BrowserPage({ ...context, above: ascend, entry: () => entry, setEntry: (next) => (entry = next), dictate });
  const modulePages = Object.fromEntries(
    modules.map((module) => [module.id, module.page({ ...context, entry: () => entry, setEntry: (next) => (entry = next), dictate, fromSettings: () => fromSettings })]),
  ) as Record<ModuleId, ModulePage>;
  const modulePage = $derived(pageOf(snapshot.screen));
  // svelte-ignore state_referenced_locally
  pageOf(initial.screen)?.opened(initial);
  let menuFocused = $state(0);
  let confirming = $state<"restart" | "shutdown">();
  /** The delays of the sleep timer are listed. */
  let timing = $state(false);
  /** What turns the PC or the screen off is listed. */
  let powering = $state(false);
  let now = $state(new Date());
  let lastInput = Date.now();
  /** How long nothing was pressed, to the second. */
  let idle = $state(0);
  /** The key that woke the screen: holding it does nothing either. */
  let woken = "";

  const t = $derived(messagesFor(snapshot.ui.language));
  const layout = $derived(layoutFor(snapshot.ui.layout));
  const Discovery = $derived(home.own?.component ?? Discover);
  const view = $derived(withRight(buildView({ ...snapshot, apps }, focused, now, t, moving), layout.more === "right", t));
  const rows = $derived.by(() => {
    const { jellyfin, youtube } = snapshot;
    const lists = shelf === "youtube" ? [youtube.items.recent, youtube.items.channels, youtube.items.earlier] : [jellyfin.items.resume, jellyfin.items.latest];
    return lists.map((row) => (row ?? []).map(({ id }) => id));
  });
  const itemIndexes = $derived(rows.map((row, i) => locate(row, shelves[shelf].items[i]!)));
  // An empty row cannot have the focus.
  const row = $derived(rows[shelves[shelf].row]?.length ? shelves[shelf].row : Math.max(0, rows.findIndex((ids) => ids.length > 0)));
  const twitch = $derived(buildTwitch(snapshot, t));
  const shelfView = $derived(
    shelf === "youtube" ? buildYouTube(snapshot, row, itemIndexes, t) : buildJellyfin(snapshot, row, itemIndexes, t),
  );
  const channelView = $derived(buildYouTubeChannel(channel, channelIndex, snapshot, t));
  const evening = new Evening();
  const settings = new SettingsPage({ ...context, themeChosen: () => evening.chosen() }, choices);
  const phone = $derived(buildPhone(snapshot, forgetting, t, phoneCard));
  const server = $derived(buildServer(entry, serverState, t));
  const assistant = $derived(buildAssistant(snapshot, exchange, t, answered));
  const question = $derived(buildQuestion(entry, snapshot, t));
  const newsView = $derived(newsPage.view(now, t));
  /** Shown above the title of a screen that the settings opened. */
  const path = $derived(fromSettings || snapshot.screen === "server" || isConnection(snapshot.screen) ? pathTo(snapshot.screen, snapshot, choices, t) : "");
  const feedsView = $derived(feedsPage.view(t));
  const feedsKeyboard = $derived(feedsPage.keyboard(t));
  const browserView = $derived(browserPage.view(t));
  const menu = $derived(
    timing
      ? buildTimerMenu(snapshot.sleep.minutes, menuFocused, t)
      : confirming
        ? buildConfirmation(confirming, menuFocused, t)
        : powering ? buildPowerMenu(snapshot.menu.failed, menuFocused, t, snapshot.sleep.minutes) : buildMenu(snapshot.menu.failed, menuFocused, t, snapshot.stage.layer === "" && isInstallable(snapshot)),
  );
  /** The menu says itself what is left. */
  const castNotice = $derived(snapshot.menu.open ? undefined : buildCastNotice(snapshot.cast, t));
  const sleepNotice = $derived(snapshot.sleep.warning && !snapshot.menu.open ? buildSleepNotice(t) : undefined);
  /** Where an arrow leads from the focused application. */
  const moveApp = (direction: Direction): number => layout.move(focused, apps.length, direction, view);
  /** The screen under the focused application, if it has one. */
  const focusedSource = $derived(screenUnder(apps[focused]));
  const tileOptions = $derived(buildTileMenu(apps[focused]?.name ?? "", apps.length, tileFocused, t, openAs(snapshot.stage, apps[focused]?.id ?? ""), Boolean(apps[focused]?.url), !layout.more && Boolean(focusedSource)));
  function screenUnder(app?: AppSnapshot) {
    if (app?.view === "twitch") return "twitch";
    if (app?.view === "browser") return "browser";
    const source = app?.source;
    if (source !== "jellyfin" && source !== "youtube") return undefined;
    return snapshot[source].status === "unconfigured" ? undefined : source;
  }
  /** A noise that is being made, or why there is none. */
  const noiseNotice = $derived(snapshot.menu.open ? undefined : buildNoiseNotice(snapshot, t));
  const voice = $derived(buildVoice(snapshot, Boolean(typing()?.dictates), t));
  const updating = $derived(snapshot.update.status === "installing");
  const starting = $derived(snapshot.apps.some((app) => app.status === "starting"));
  /** Chosen in Discover, which says so. The layouts show their own applications start. */
  const opening = $derived(buildOpening(snapshot, t));

  const layer = $derived(snapshot.stage.layer);
  const phase = $derived(phaseAt(snapshot, idle, trial.on));
  const saver = $derived(drawnNames.find((name) => name === (phase === "black" ? "black" : saverOf(snapshot.ui, snapshot.photos))));
  /** The home screen or one of its screens shows. */
  const atHome = $derived(layer === "" || layer === "home");
  const panels = $derived(layer === "" || layer === "menu");
  /** The list of the applications without one under it: the home screen stays behind. */
  const overPage = $derived(listedOverPage(snapshot.stage));
  /** What is new, read before it is installed. */
  let noteAnswer = $state(1);
  let noteScreen = $state<UpdateNote>();
  const noteOpen = $derived(note.open && panels && isInstallable(snapshot));
  $effect(() => {
    if (!noteOpen) noteAnswer = 1;
    if (!panels) note.open = false; // not later, over something else
  });
  /** Asked before the first video. It keeps what it said while it leaves. */
  const engineOpen = $derived(atHome && snapshot.videoEngine.status !== "");
  // svelte-ignore state_referenced_locally
  let engineAnswer = $state(1);
  // svelte-ignore state_referenced_locally
  let engineView = $state.raw(buildEngine(initial, 1, messagesFor(initial.ui.language)));
  $effect.pre(() => {
    if (snapshot.videoEngine.status) engineView = buildEngine(snapshot, engineAnswer, t);
    else engineAnswer = 1;
  });
  const homeShows = $derived(atHome && !snapshot.screen);
  /** Instead of how to use AirPlay. */
  const musicShows = $derived(snapshot.screen === "airplay" && Boolean(snapshot.cast.music));
  const discovering = $derived(home.tab === "discover");
  const twitchSide = $derived(
    atHome && snapshot.screen === "twitch" && !twitch.panel ? neededSide(buildPages(pages, 0, "", t, twitchTextsFor(snapshot.ui.language))) : "",
  );
  // The PC is only looked at while the panel shows.
  const settingsOpen = $derived(panels && snapshot.screen === "settings");
  $effect(() => {
    if (settingsOpen) untrack(() => settings.shown());
  });
  const statsOpen = $derived(panels && snapshot.screen === "stats");
  $effect(() => {
    if (statsOpen) return stats.watch();
  });
  // An application in a corner is a window above this page.
  const side = $derived(
    tileMenu ? "right" : voice || card.view || (switcher.open && !switcher.view.moving) ? "bottom" : homeShows && discovering ? "bottom" : twitchSide,
  );
  /** Where the application in a corner is once it has made room for Discover. */
  const discoverHome = $derived.by(() => {
    if (!cornered) return view;
    return { ...view, aside: snapshot.stage.place.endsWith("left") ? "left" as const : "right" as const };
  });
  let sideAsked = "";
  $effect(() => {
    if (side !== sideAsked) void backend.makeRoom((sideAsked = side));
  });
  $effect.pre(() => void document.documentElement.classList.toggle("clear", layer !== "" && !overPage));
  $effect(() => {
    const painted = layer;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let frame = 0;
    const tell = () => {
      clearTimeout(timer);
      cancelAnimationFrame(frame);
      void backend.layerReady(painted);
    };
    // The second frame comes after the paint. A covered window may have none.
    timer = setTimeout(tell, 100);
    frame = requestAnimationFrame(() => (frame = requestAnimationFrame(tell)));
    return () => {
      clearTimeout(timer);
      cancelAnimationFrame(frame);
    };
  });

  // It plays whatever screen shows.
  $effect(() => radio.follow(snapshot));
  $effect(() => () => radio.stop());

  // Phones take the theme that shows, that of the evening included.
  let themeShown = $state("");
  $effect(() => void (themeShown && backend.shownTheme(themeShown)));
  $effect(() => void (themeShown && backend.volumeLook(volumeLook())));

  // Phones show the list of the TV. As text, most snapshots change nothing and tell nothing.
  const phoneSettings = $derived(snapshot.phone.enabled ? JSON.stringify(settingsForPhone(snapshot, choices, t)) : "");
  $effect(() => void (phoneSettings && backend.shownSettings(JSON.parse(phoneSettings))));

  // Before the first paint, which would otherwise have no colours.
  $effect.pre(() => {
    // Under an application, or left alone for a while.
    const quiet = layer === "app" || idle >= 10_000;
    const { theme, dim } = evening.next(snapshot.ui, now, sunsetOf(snapshot, now), quiet);
    applyTheme((themeShown = theme));
    document.documentElement.classList.toggle("evening", dim);
  });
  $effect.pre(() => applyMotion(snapshot.ui.motion));
  $effect.pre(() => applyHighlight(snapshot.ui.highlight));
  // An application in a corner has its own size: the page keeps the usual one around it.
  const cornered = $derived(snapshot.stage.open.some(({ mode }) => mode === "corner"));
  $effect.pre(() => applyScale(cornered ? undefined : snapshot.ui.scale));
  $effect(() => {
    document.documentElement.lang = device.language = t.locale;
  });
  // Phones show the same line, to fill it with their own keyboard.
  const line = $derived(snapshot.menu.open || updating ? undefined : typing());
  // A password that is typed here is not for them to show.
  const lineValue = $derived(line && !line.secret ? line.value : "");
  const lineAddress = $derived(Boolean(line?.address));
  $effect(() => void backend.typing(Boolean(line), lineValue, lineAddress));
  $effect(() => {
    backend.onText(({ text, done }) => {
      // The phone sends the whole line each time: nothing is lost.
      if (wake()) return;
      line?.replace(text);
      if (done) line?.submit();
    });
    backend.onOrder((intent) => {
      if (!wake() && !updating && !snapshot.menu.open) void obey(intent);
    });
    backend.onPlay((play) => {
      // Like any button, but those who come, go or let go are always counted.
      if ((play.do === "down" || play.do === "choose") && wake() && play.do === "down") return;
      for (const page of Object.values(modulePages)) page.phonePlay?.(play);
    });
    backend.onHome(() => {
      // It only closes what a tile has opened.
      const plain = !tileMenu && !moving;
      leaveTile();
      if (!wake()) home.home(plain && homeShows && layer === "" && !snapshot.menu.open);
    });
    backend.onHold(() => {
      if (wake()) return;
      if (atHome && snapshot.screen === "twitch") openStreamPage();
      else openOptions();
    });
    backend.onChange(update);
    backend.onVoice(() => {
      // Like any button, the first press only wakes the screen.
      if (!wake()) void listen();
    });
    backend.onPad(({ up, ...event }) => (up ? onrelease(event.key, true) : device.controller(event, true) && onpad(event)));
    backend.onKeys((name) => device.source(name));
    void backend.snapshot().then(update); // something may have changed meanwhile
    const timer = setInterval(() => {
      now = new Date();
      // The wait starts once nothing else holds the screen.
      if (blocked(snapshot) || modulePage?.playing) lastInput = Date.now();
      idle = Date.now() - lastInput;
    }, 1000);
    void backend.alive();
    backend.onPing(() => void backend.alive());
    return () => clearInterval(timer);
  });

  function update(next: Snapshot): void {
    if (next.revision < snapshot.revision) return; // arrived late
    if (next.screen !== snapshot.screen) {
      fromSettings = snapshot.screen === "settings";
      if (next.screen) [beneath, descending] = [descending === next.screen ? next.screen : "", ""];
      entry = entryFor(next);
      pageOf(next.screen)?.opened(next);
      if (next.screen === "feeds") feedsPage.opened(snapshot.screen);
      browserPage.reset();
      forgetting = undefined;
      phoneCard = "";
    }
    if (next.screen === "jellyfin" || next.screen === "youtube") shelf = next.screen;
    if (next.screen !== "youtube" || !next.youtube.items.channels?.length) channelOpen = false;
    if (!next.menu.open) {
      menuFocused = 0;
      confirming = undefined;
      timing = powering = false;
    }
    if (isNewExchange(snapshot.assistant, next.assistant)) {
      newExchange();
      card.answering();
    }
    const before = snapshot;
    // Only then: a mouse that shakes counts as a key for Windows.
    if (next.stage.layer !== before.stage.layer || next.screen !== before.screen || next.menu.open !== before.menu.open || next.voice.status !== before.voice.status) device.follow(next.device);
    const opened = next.screen === "twitch" && snapshot.screen !== "twitch";
    const signedIn = snapshot.twitch.status === "code" && next.twitch.status !== "code";
    // The home screen over an application starts on that one.
    if (next.stage.layer === "home" && snapshot.stage.layer !== "home") {
      const under = next.stage.open.find(({ mode }) => mode === "main")?.app;
      homeFocused = Math.max(0, next.apps.findIndex(({ id }) => id === under));
    }
    snapshot = next;
    connectionsPage.follow(next, before);
    if (next.screen === "radio" && before.screen !== "radio") radio.opened();
    if (next.screen === "airplay" && next.cast.music && !(before.screen === "airplay" && before.cast.music)) music.opened();
    // Home and Power act before the page hears of them.
    if (next.screen !== before.screen || next.menu.open !== before.menu.open || blocked(next)) wake();
    if (next.screen !== before.screen || next.stage.layer !== before.stage.layer || next.menu.open !== before.menu.open) home.arrive();
    if (next.stage.layer !== before.stage.layer) {
      wake(); // it may have slept for hours under an application
      leaveTile();
      if (next.stage.layer === "switcher") switcher.reset();
    } else {
      switcher.follow(before);
    }
    // Something else needs the screen.
    if (next.menu.open || next.screen || updating || starting) leaveTile();
    if (opened || signedIn || (next.twitch.adding && !next.twitch.leaving && !before.twitch.adding)) pages.reset();
    pages.follow(next.twitch.items);
    if (opened) searchSpoken();
  }

  /** Down on an application: the home screen leaves by the top, as when scrolling. */
  function descend(screen: "jellyfin" | "youtube" | "twitch" | "browser"): void {
    descending = screen;
    void backend.show(screen);
  }

  /** Up from the top of a screen: back to its application, wherever it was opened from.
      Holding the arrow stops at the top first. */
  function ascend(event: Press): void {
    if (event.repeat || starting || (snapshot.twitch.adding && !snapshot.twitch.leaving) || snapshot.twitch.player.status === "starting") return;
    const index = apps.findIndex((app) => screenUnder(app) === snapshot.screen);
    if (index >= 0) {
      homeFocused = index;
      home.applications();
    }
    beneath = snapshot.screen;
    void backend.closeScreen();
  }

  function searchSpoken(): void {
    if (spokenSearch) pages.search(spokenSearch);
    spokenSearch = "";
  }

  /** The first tab of the home screen. */
  async function discover(): Promise<void> {
    home.discover(homeShows);
    await backend.goHome();
  }

  function pageOf(screen: Snapshot["screen"]): ModulePage | undefined {
    const module = moduleOf(screen);
    return module && modulePages[module.id];
  }

  /** An entry of a module, chosen in Discover. */
  async function openEntry(id: ModuleId, entry: string): Promise<void> {
    const page = modulePages[id];
    page.show?.(entry);
    // Not for the next time it opens.
    await backend.show(id).catch(() => page.show?.(""));
  }

  /** Asked aloud. */
  async function openModule(id: ModuleId, number: number): Promise<void> {
    modulePages[id].asked(number);
    await backend.show(id);
  }

  async function searchTwitch(text: string): Promise<void> {
    spokenSearch = text;
    if (snapshot.screen === "twitch") searchSpoken();
    if (snapshot.screen !== "twitch" || !atHome) await backend.show("twitch");
  }

  /** Reports whether the screen was protecting itself. */
  function wake(): boolean {
    const was = phase !== "";
    lastInput = Date.now();
    idle = 0;
    trial.on = false;
    return was;
  }

  function onkeydown(event: KeyboardEvent): void {
    if (!device.key({ key: aliases[event.key] ?? event.key, repeat: event.repeat })) return event.preventDefault();
    // Nor the volume nor the music need a picture.
    if (snapshot.menu.black) {
      if (/^(Audio|Media)/.test(event.key)) return;
      event.preventDefault();
      woken = aliases[event.key] ?? event.key;
      return leaveBlack(event.repeat);
    }
    // Any key wakes, known or not.
    if (wake()) {
      event.preventDefault();
      woken = aliases[event.key] ?? event.key;
      return;
    }
    if (event.repeat && (aliases[event.key] ?? event.key) === woken) return;
    woken = "";
    // AltGr, which some characters need, counts as Ctrl and Alt on Windows.
    if ((event.altKey || event.ctrlKey || event.metaKey) && !event.getModifierState("AltGraph")) return;
    const line = snapshot.menu.open || updating ? undefined : typing();
    if (line?.accepts(event.key)) {
      event.preventDefault();
      line.type(event.key);
      return;
    }
    if (menuKeys.includes(event.key)) {
      event.preventDefault();
      if (!event.repeat) void backend.toggleMenu();
      return;
    }
    const key = aliases[event.key] ?? event.key;
    if (!directions[key] && key !== "Enter" && key !== "Escape") return;
    event.preventDefault();
    press({ key, repeat: event.repeat });
  }

  function leaveBlack(repeat: boolean): void {
    if (!repeat) void backend.closeMenu();
  }

  function onrelease(key: string, pad = false): void {
    if (device.release(aliases[key] ?? key, pad) && (aliases[key] ?? key) === "Enter") hold.release();
    modulePage?.release?.(aliases[key] ?? key);
  }

  function onpaste(event: ClipboardEvent): void {
    if (!snapshot.menu.open && !wake()) typing()?.write(event.clipboardData?.getData("text/plain") ?? "");
  }

  /** The line that receives what is typed or said. */
  function typing(): Entry | undefined {
    // Its panel also shows over an application.
    if (settingsOpen) return settings.entry;
    if (!atHome) return undefined;
    if (entry) return entry;
    return snapshot.screen === "twitch" && !twitch.panel ? pages.entry : undefined;
  }

  /** The buttons of a controller that the remote does not have, or the same as its own. */
  function onpad({ key, repeat }: Press): void {
    if (key === padKeys.used) return;
    if (snapshot.menu.black) return leaveBlack(repeat);
    if (directions[key] || key === "Enter" || key === "Escape") return press({ key, repeat });
    const line = voice || snapshot.menu.open || updating ? undefined : typing();
    if (wake()) woken = key;
    else if (repeat && key === woken) return;
    else if (key === padKeys.voice) {
      if (!repeat) void backend.voiceButton();
    } else if (line && !key.startsWith("Scroll")) line.shortcut(key);
    else if (turnOf(key)) {
      if (!repeat) turn(turnOf(key) as -1 | 1);
    } else {
      woken = "";
      for (const arrow of arrowsOf(key, sideways)) press(arrow);
    }
  }

  /** What shows is a line rather than a page: the triggers go along it. */
  const sideways = $derived.by(() => {
    if (layer === "switcher") return true;
    if (snapshot.menu.open || !atHome) return false;
    if (snapshot.screen === "twitch") return pages.page?.kind === "channel" || pages.page?.kind === "results";
    if (modulePage) return Boolean(modulePage.sideways);
    if (snapshot.screen) return shelf === snapshot.screen && !channelOpen;
    if (home.onTabs) return false;
    return discovering ? Boolean(home.own?.sideways) : layout.move(0, apps.length, "down", view) === 0;
  });

  /** LB and RB: what is before or after the tab, the list or the day that shows. */
  function turn(by: -1 | 1): void {
    if (voice || snapshot.menu.open || updating || engineOpen || starting || opening || layer === "app" || layer === "card" || layer === "switcher") return;
    leaveTile();
    if (homeShows) home.turn(by);
    else if (snapshot.screen === "twitch") {
      if (!twitch.panel) pages.turn(by);
    } else if (snapshot.screen === "settings") settings.turnMenu(by);
    else if (snapshot.screen === "stats") stats.turn(by);
    else if (snapshot.screen === "news") newsPage.turn(by);
    else if (snapshot.screen === "feeds") feedsPage.turn(by);
    else modulePage?.turn?.(by);
  }

  /** Writes what the user says if there is a line to fill, else obeys. */
  async function listen(): Promise<void> {
    wake();
    if (updating || snapshot.menu.open) return;
    const line = typing();
    card.reset();
    if (!line?.dictates) return card.during(async () => obey(await backend.command()));
    const text = await backend.dictate();
    if (text && typing() === line) line.write(text); // the screen may have been left
  }

  async function obey(intent: Intent): Promise<void> {
    const { kind, app, text, number } = intent;
    if (!kind) return; // the panel says why
    if (!atHome) return card.obey(intent);
    await backend.closeVoice(kind === "back");
    const outcome = await carryOut(backend, intent);
    if (outcome === "nothing") card.cannot();
    if (outcome !== "other") return;
    if (kind === "open") await backend.open(app);
    else if (kind === "discover") await discover();
    else if (kind === "home") await backend.closeScreen();
    else if (kind === "back") press({ key: "Escape", repeat: false }, true);
    else if (isModule(kind)) await openModule(kind, number);
    else if (kind === "corner" || kind === "close") await card.arrange(kind, app);
    else if (kind === "sleep_timer" || kind === "sleep_cancel") await card.sleep(kind, number);
    else if (kind === "twitch_search") await searchTwitch(text);
    else if (kind === "ask") {
      await backend.show("assistant");
      await ask(text);
    }
  }

  /** Every way to control the home screen ends here. */
  function press(event: Press, spoken = false): void {
    const direction = directions[event.key];
    // Like any TV, the first press only wakes the screen.
    if (wake()) {
      woken = event.key;
      return;
    }
    if (event.repeat && event.key === woken) return;
    woken = "";
    if (!event.repeat) hold.cancel();
    if (updating) {
      // The programs are being replaced: nothing can start.
    } else if (sleepNotice && !voice && (event.key === "Enter" || event.key === "Escape")) {
      if (event.repeat) return;
      void (event.key === "Enter" ? backend.setSleepTimer(0) : backend.hideSleepWarning());
    } else if (castNotice && !voice && (event.key === "Enter" || event.key === "Escape")) {
      if (!event.repeat) void backend.hideCastCode();
    } else if (snapshot.noise.status && !voice && !snapshot.menu.open && (event.key === "Enter" || event.key === "Escape")) {
      if (!event.repeat) void backend.stopNoise();
    } else if (voice && !spoken) {
      onvoicekey(event);
    } else if (snapshot.menu.open) {
      onmenukey(event, direction);
    } else if (engineOpen) {
      onenginekey(event, direction);
    } else if (noteOpen) {
      onnotekey(event, direction);
    } else if (layer === "app") {
      // The application has the remote.
    } else if (layer === "switcher") {
      switcher.press(event, direction);
    } else if (card.press(event, direction)) {
      // It was for the card.
    } else if (snapshot.screen === "twitch") {
      ontwitchkey(event, direction);
    } else if (snapshot.screen === "jellyfin" || snapshot.screen === "youtube") {
      onshelfkey(event, direction);
    } else if (snapshot.screen === "settings") {
      settings.press(event, direction);
    } else if (snapshot.screen === "stats") {
      stats.press(event, direction);
    } else if (snapshot.screen === "phone") {
      onphonekey(event, direction);
    } else if (musicShows) {
      music.press(event, direction);
    } else if (isCast(snapshot.screen)) {
      oncastkey(event, snapshot.screen);
    } else if (entry) {
      entry.press(event, direction);
    } else if (isConnection(snapshot.screen)) {
      connectionsPage.press(event, direction);
    } else if (snapshot.screen === "news") {
      newsPage.press(event, direction);
    } else if (snapshot.screen === "radio") {
      radio.press(event, direction, (tap, long) => hold.start(tap, long));
    } else if (snapshot.screen === "feeds") {
      feedsPage.press(event, direction);
    } else if (snapshot.screen === "browser") {
      browserPage.press(event, direction, (tap, long) => hold.start(tap, long));
    } else if (snapshot.screen === "assistant") {
      onassistantkey(event, direction);
    } else if (modulePage) {
      modulePage.press(event, direction);
    } else if (tileMenu) {
      ontilekey(event, direction);
    } else if (moving) {
      onmovekey(event, direction);
    } else if (event.key === "Escape") {
      if (opening) void backend.cancel();
      else if (layer !== "home") home.back(event);
      else if (!event.repeat) void backend.returnToApp();
    } else if (opening) {
      // One thing at a time: Back cancels, the rest waits.
    } else if (home.press(event, direction, (tap, long) => hold.start(tap, long))) {
      // It was for the tabs or for Discover.
    } else if (direction === "up" && moveApp(direction) === focused) {
      home.toTabs(event);
    } else if (direction === "left" && moveApp(direction) === focused) {
      home.toDiscover(event);
    } else if (direction && direction === layout.more && !event.repeat && focusedSource) {
      descend(focusedSource);
    } else if (direction) {
      homeFocused = moveApp(direction);
    } else if (!event.repeat) {
      const app = apps[focused];
      if (app) hold.start(() => openTile(app), openTileMenu);
    }
  }

  function openTile({ id, view }: AppSnapshot): void {
    const open = view ? undefined : openAs(snapshot.stage, id);
    if (!open) void backend.open(id);
    else if (open.mode === "main" && layer === "home") void backend.returnToApp();
    else void backend.switchTo(open.id);
  }

  /** The right button of the mouse, on something: holds OK, or goes back when that does nothing. */
  function rightClick(): void {
    if (moving) leaveTile();
    else if (starting || opening || (snapshot.screen === "twitch" && !pages.stream)) click({ key: "Escape", repeat: false });
    else if (snapshot.screen === "twitch") openStreamPage();
    else openOptions();
  }

  /** What holding OK does on the home screen. */
  function openOptions(): void {
    if (engineOpen) return;
    if (atHome && snapshot.screen === "browser") {
      if (!entry && !starting && !snapshot.menu.open && !updating && !voice) browserPage.options();
    } else if (atHome && snapshot.screen === "radio") {
      if (!snapshot.menu.open && !updating && !voice) radio.options();
    } else if (!discovering && !home.onTabs) openTileMenu();
    else if (homeShows && !snapshot.menu.open && !updating && !opening && !voice) home.options();
  }

  function openTileMenu(): void {
    if (!atHome || snapshot.screen || snapshot.menu.open || updating || tileMenu) return;
    if (starting || moving || voice || tileOptions.items.length === 0) return;
    tileFocused = 0;
    tileMenu = true;
  }

  function ontilekey(event: Press, direction?: Direction): void {
    if (direction) {
      const by = direction === "up" ? -1 : direction === "down" ? 1 : 0;
      tileFocused = Math.max(0, Math.min(tileOptions.items.length - 1, tileFocused + by));
    } else if (!event.repeat) {
      tileMenu = false;
      if (event.key === "Escape") return;
      const { id, url } = apps[focused]!;
      const open = openAs(snapshot.stage, id);
      const action = tileOptions.items[tileFocused]?.action;
      if (action === "browse") return void (focusedSource && descend(focusedSource));
      if (action === "hide") return void backend.setAppHidden(id, true);
      if (action === "unpin") return void backend.pinSite(url, false);
      if (action === "corner") return void (open && backend.putInCorner(open.id));
      if (action === "reduce") return void (open && backend.reduce(open.id));
      if (action === "close") return void (open && backend.closeApp(open.id));
      if (action !== "move") return;
      movedFrom = focused;
      order = apps.map(({ id }) => id);
      moving = true;
    }
  }

  function onmovekey(event: Press, direction?: Direction): void {
    if (direction) {
      const to = moveApp(direction);
      order = moveTo(apps.map(({ id }) => id), focused, to);
      homeFocused = to;
    } else if (event.key === "Escape") {
      leaveTile();
    } else if (!event.repeat) {
      moving = false;
      if (focused === movedFrom) order = undefined;
      else void saveOrder(apps.map(({ id }) => id));
    }
  }

  async function saveOrder(ids: string[]): Promise<void> {
    order = ids;
    try {
      await backend.setAppOrder(ids);
      update(await backend.snapshot());
    } finally {
      if (order === ids) order = undefined;
    }
  }

  /** Closes the options of an application, and gives up its move. */
  function leaveTile(): void {
    hold.cancel();
    tileMenu = false;
    if (!moving) return;
    moving = false;
    order = undefined;
    homeFocused = movedFrom;
  }

  /** A click has no length. */
  function click(event: Press): void {
    press(event);
    hold.release();
  }

  function onassistantkey(event: Press, direction?: Direction): void {
    if (assistant.panel) {
      // Something starts: only Back does something.
      if (event.key === "Escape" && !event.repeat) void backend.cancel();
    } else if (assistant.grid) {
      onchoicekey(event, direction);
    } else if (event.key === "Escape") {
      if (event.repeat) return;
      void backend.stopAnswer();
      void backend.closeScreen();
    } else if (direction === "up" || direction === "down") {
      exchange = moveAssistant(exchange, direction, snapshot.assistant.turns.length);
    } else if (!direction && !event.repeat && !snapshot.assistant.busy) {
      entry = questionEntry();
    }
  }

  function onchoicekey(event: Press, direction?: Direction): void {
    const { choices } = snapshot.assistant;
    if (direction) {
      answered.picked = moveInGrid(answered.picked, choices.length, streamColumns(), direction);
    } else if (event.repeat) {
      return;
    } else if (event.key === "Escape") {
      answered.dismissed = true;
    } else {
      const choice = choices[answered.picked];
      if (!choice) return;
      answered.chosen = choice.source;
      void playChoice(backend, choice);
    }
  }

  function newExchange(): void {
    exchange = 0;
    answered = freshPage();
  }

  function questionEntry(): Entry {
    return new Entry({
      use: "text",
      keyboard: snapshot.ui.keyboard,
      maxLength: 300,
      dictate,
      cancel: () => (entry = undefined),
      submit: (text) => {
        if (!text) return;
        entry = undefined;
        void ask(text);
      },
    });
  }

  function ask(text: string): Promise<void> {
    newExchange();
    return backend.ask(text, factsOf(snapshot, new Date(), t));
  }

  function onvoicekey(event: Press): void {
    if (event.repeat) return;
    if (event.key === "Enter" && snapshot.voice.status === "listening") void backend.voiceButton();
    else if (event.key === "Escape" || snapshot.voice.code) void backend.closeVoice(atHome);
  }

  function openStreamPage(): void {
    hold.cancel();
    if (!twitch.panel && !updating && !voice && !snapshot.menu.open) pages.hold();
  }

  function ontwitchkey(event: Press, direction?: Direction): void {
    const opening = snapshot.twitch.player.status === "starting";
    if (twitch.panel && direction === "up") ascend(event);
    else if (!twitch.panel && event.key === "Enter" && pages.stream) {
      if (!event.repeat) hold.start(() => pages.press(event), openStreamPage);
    } else if (!twitch.panel) pages.press(event, direction);
    else if (event.key === "Escape" && !event.repeat) void (opening ? backend.cancel() : backend.closeScreen());
  }

  function openChannel(chosen: OpenChannel["channel"]): void {
    const opened: OpenChannel = { channel: chosen, status: "loading", videos: [] };
    channel = opened;
    channelOpen = true;
    channelIndex = 0;
    const show = (change: Partial<OpenChannel>) => {
      if (channel === opened) channel = { ...opened, ...change }; // else another one was opened
    };
    void backend.youtubeChannel(chosen.id).then(
      (videos) => show({ status: "done", videos: videos ?? [] }),
      () => show({ status: "failed" }),
    );
  }

  function onchannelkey(event: Press, direction?: Direction): void {
    const { status, videos } = channel!;
    if (event.key === "Escape") {
      if (event.repeat) return;
      if (starting) void backend.cancel();
      else channelOpen = false;
    } else if (starting) {
      // Only Back does something here.
    } else if (direction) {
      channelIndex = moveInGrid(channelIndex, videos.length, streamColumns(), direction);
    } else if (!event.repeat) {
      const video = videos[channelIndex];
      if (video) void backend.playVideo(video.id);
      else if (status === "failed") openChannel(channel!.channel);
    }
  }

  function onshelfkey(event: Press, direction?: Direction): void {
    if (channelOpen) return onchannelkey(event, direction);
    const ids = rows[row]!;
    const focus = shelves[shelf];
    if (event.key === "Escape") {
      void (starting ? backend.cancel() : backend.closeScreen());
    } else if (direction === "up" && !rows.slice(0, row).some(({ length }) => length > 0)) {
      ascend(event);
    } else if (starting || ids.length === 0) {
      // Only Back does something here.
    } else if (direction === "up" || direction === "down") {
      const full = rows.flatMap((ids, i) => (ids.length > 0 ? [i] : []));
      focus.row = full[full.indexOf(row) + (direction === "up" ? -1 : 1)] ?? row;
    } else {
      const index = direction ? moveInRow(itemIndexes[row]!, ids.length, direction) : itemIndexes[row]!;
      focus.row = row;
      focus.items[row] = { id: ids[index]!, index };
      if (direction || event.repeat) return;
      const chosen = snapshot.youtube.items.channels?.[index];
      if (shelf === "youtube" && row === 1 && chosen) openChannel(chosen);
      else void (shelf === "youtube" ? backend.playVideo(ids[index]!) : backend.playItem(ids[index]!));
    }
  }

  function onenginekey(event: Press, direction?: Direction): void {
    if (direction) {
      if (direction === "left" || direction === "right") engineAnswer = direction === "left" ? 0 : 1;
    } else if (event.repeat) return;
    else if (event.key === "Escape" || engineView.focused === 0) void backend.cancelVideoEngine();
    else void backend.installVideoEngine();
  }

  function onnotekey(event: Press, direction?: Direction): void {
    if (direction === "up" || direction === "down") noteScreen?.scroll(direction);
    else if (direction) noteAnswer = direction === "left" ? 0 : 1;
    else if (!event.repeat) {
      note.open = false;
      if (event.key === "Enter" && noteAnswer === 1) void backend.continueUpdate();
    }
  }

  function onphonekey(event: Press, direction: Direction | undefined): void {
    if (event.repeat) return;
    if (forgetting !== undefined) {
      if (direction) return void (forgetting = direction === "left" ? 0 : direction === "right" ? 1 : forgetting);
      if (event.key === "Enter" && forgetting === 1) void backend.forgetPhones();
      return void (forgetting = undefined);
    }
    const other = otherAddress(snapshot, phoneCard);
    if (direction === "up" || direction === "down") {
      const all = phoneAddresses(snapshot);
      const from = all.findIndex((address) => (other ? address === other : address.used));
      phoneCard = all[Math.max(0, Math.min(all.length - 1, from + (direction === "down" ? 1 : -1)))]?.card ?? "";
    } else if (event.key === "Enter" && other) {
      // Only now: a phone used as the remote would lose the TV by moving.
      void backend.usePhoneCard(other.card);
    } else if (event.key === "Escape") {
      void (fromSettings ? backend.show("settings") : backend.closeScreen());
    } else if (event.key === "Enter" && snapshot.phone.status === "ready") {
      forgetting = 0;
    }
  }

  function oncastkey({ key, repeat }: Press, id: CastId): void {
    if (repeat) return;
    if (key === "Escape") void backend.closeScreen();
    else if (key === "Enter") void backend.setOption(id, String(!snapshot.cast[id].on));
  }

  function entryFor(next: Snapshot): Entry | undefined {
    return next.screen === "server" ? serverEntry(next) : undefined;
  }

  function dictate(): void {
    void backend.voiceButton();
  }

  function serverEntry(next: Snapshot): Entry {
    serverState = "";
    return new Entry({
      use: "address",
      keyboard: next.ui.keyboard,
      value: next.settings.server,
      cancel: () => void backend.show("settings"),
      changing: () => {
        if (serverState === "checking") return false;
        serverState = "";
        return true;
      },
      submit: (address) => {
        if (serverState === "checking") return;
        const force = serverState === "unreachable";
        serverState = "checking";
        void backend.setServer(address, force).then(
          // Without an error, the page is about to close.
          (error) => error && (serverState = error),
          () => (serverState = "unsaved"),
        );
      },
    });
  }

  /** Puts the focus on what the mouse points at. */
  function point(index: number, line: number): void {
    if (snapshot.menu.open) menuFocused = index;
    else if (engineOpen) engineAnswer = index;
    else if (noteOpen) noteAnswer = index;
    else if (statsOpen) stats.point(index, line);
    else if (tileMenu) tileFocused = index;
    else if (layer === "switcher") switcher.point(index, line);
    else if (layer === "card") card.point(index);
    else if (entry) entry.place = { row: line, column: index };
    else if (snapshot.screen === "twitch") pages.point(index, line);
    else if (channelOpen) channelIndex = index;
    else if (snapshot.screen === "jellyfin" || snapshot.screen === "youtube") {
      const focus = shelves[shelf];
      focus.row = line;
      focus.items[line] = { id: rows[line]![index] ?? "", index };
    } else if (snapshot.screen === "settings") {
      settings.point(index, line);
    } else if (snapshot.screen === "phone") forgetting = forgetting === undefined ? undefined : index;
    else if (modulePage) modulePage.point(index, line);
    else if (isConnection(snapshot.screen)) connectionsPage.point(index, line);
    else if (snapshot.screen === "news") newsPage.point(index, line);
    else if (snapshot.screen === "radio") radio.point(index);
    else if (musicShows) music.point(index);
    else if (snapshot.screen === "feeds") feedsPage.point(index, line);
    else if (snapshot.screen === "browser") browserPage.point(index, line);
    else if (snapshot.screen === "assistant") answered.picked = index;
    else if (!opening && !moving) {
      home.point(index, line);
      if (!home.onTabs && !discovering) homeFocused = index;
    }
  }

  /** The key that a hint on the screen names. */
  function pressHint(button: string): void {
    const key = keyNamed(button);
    if (directions[key] || key === "Enter" || key === "Escape") click({ key, repeat: false });
    else if (turnOf(key) && !wake()) turn(turnOf(key) as -1 | 1);
  }

  function onmenukey(event: Press, direction?: Direction): void {
    if (event.key === "Escape") {
      if (timing) leaveTimer();
      else if (confirming) leaveConfirmation(confirming);
      else if (powering) {
        powering = false;
        menuFocused = menuActions.indexOf("power");
      } else void backend.closeMenu();
    } else if (direction) {
      menuFocused = moveInRows(menuFocused, menu.items.length, timing ? timerColumns : confirming ? menu.items.length : powering ? powerColumns : menuColumns, direction);
    } else if (!event.repeat) {
      const { action, minutes } = menu.items[menuFocused]!;
      if (action === "power") {
        powering = true;
        menuFocused = 0;
        return;
      }
      if (action === "timer") {
        timing = true;
        // On the way to stop it, when one runs.
        menuFocused = snapshot.sleep.minutes ? timerMinutes.indexOf(0) : 0;
        return;
      }
      if (action === "after") {
        void backend.setSleepTimer(minutes!);
        return leaveTimer();
      }
      if (!confirming && needsConfirmation(action)) {
        confirming = action;
        menuFocused = 0;
        return;
      }
      if (confirming) leaveConfirmation(confirming);
      if (action === "update") {
        note.open = true;
        void backend.closeMenu();
      } else if (action === "settings") {
        settings.reset();
        void backend.show("settings");
      } else if (action === "phone") {
        void backend.show("phone");
      } else if (action !== "cancel") {
        void backend.power(action);
      }
    }
  }

  /** Back to the list, where the timer is. */
  function leaveTimer(): void {
    timing = false;
    menuFocused = powerActions.indexOf("timer");
  }

  /** Back to the list, where it was. */
  function leaveConfirmation(action: "restart" | "shutdown"): void {
    confirming = undefined;
    menuFocused = powerActions.indexOf(action);
  }
</script>

<svelte:window {onkeydown} {onpaste} onkeyup={({ key }) => onrelease(key)} onfocus={wake} onblur={() => hold.cancel()} />
<Pointer
  {wake}
  {point}
  press={click}
  {pressHint}
  options={rightClick}
  menu={() => void backend.toggleMenu()}
  holds={atHome && !typing() && ["twitch", "radio", "browser"].includes(snapshot.screen)}
  home={homeShows && !snapshot.menu.open && !tileMenu}
  vertical={discovering ? !home.own?.sideways : layout.more === "right"}
  labels={{ back: t.back, menu: t.power.title }}
/>

<div class="pages" hidden={!atHome && !overPage}>
  <div class={["home", { left: beneath !== "" && beneath === snapshot.screen }]}>
    <TabSlide tab={home.tab} slides={home.slides && homeShows}>
      {#snippet left()}<Discovery view={home.view} home={discoverHome} />{/snippet}
      {#snippet right()}<layout.component view={{ ...view, away: home.onTabs }} />{/snippet}
    </TabSlide>
    {#if !moving && !(opening && homeShows)}
      <Tabs view={home.tabs} reachable={discovering ? home.view.row >= 0 && home.view.atTop : moveApp("up") === focused} />
    {/if}
  </div>
  <Screen view={{ title: "", note: "", hue: 250, ...opening }} open={homeShows && discovering && Boolean(opening)} clock={view.clock} />
  <TwitchScreens {pages} language={snapshot.ui.language} open={snapshot.screen === "twitch"} beneath={beneath === "twitch"} clock={view.clock} {...twitch} />
  <ShelfScreen view={shelfView} open={snapshot.screen === "jellyfin" || snapshot.screen === "youtube"} beneath={beneath === shelf} clock={view.clock} />
  <YouTubeChannel view={channelView} open={channelOpen} clock={view.clock} />
  <Keyboard view={{ ...server, path }} open={snapshot.screen === "server"} clock={view.clock} />
  {#each modules as { id, Screens } (id)}<Screens page={modulePages[id]} clock={view.clock} {path} />{/each}
  <News view={newsView} open={snapshot.screen === "news"} clock={view.clock} labels={newsTextsFor(snapshot.ui.language)} />
  <Screen view={buildCast(snapshot, "airplay", t)} open={snapshot.screen === "airplay" && !musicShows} clock={view.clock} />
  <Music view={music.view(now.getTime())} title={t.settings.airplay} hue={250} focused={music.focused} open={musicShows} clock={view.clock} />
  <Screen view={buildCast(snapshot, "miracast", t)} open={snapshot.screen === "miracast"} clock={view.clock} />
  <Radio view={radio.view()} open={snapshot.screen === "radio"} clock={view.clock} />
  <Feeds view={{ ...feedsView, path }} open={snapshot.screen === "feeds" && !entry} clock={view.clock} />
  <Keyboard view={{ ...feedsKeyboard, path }} open={snapshot.screen === "feeds" && Boolean(entry)} clock={view.clock} />
  <Settings view={{ ...connectionsPage.view(t), path }} open={isConnection(snapshot.screen) && !entry} clock={view.clock} />
  <Keyboard view={{ ...connectionsPage.keyboard(t), path }} open={isConnection(snapshot.screen) && Boolean(entry)} clock={view.clock} />
  <Browser view={browserView} open={snapshot.screen === "browser" && !entry} beneath={beneath === "browser"} clock={view.clock} />
  <Keyboard view={browserPage.keyboard(t)} open={snapshot.screen === "browser" && Boolean(entry)} clock={view.clock} />
  <Assistant view={assistant} open={snapshot.screen === "assistant" && !entry} clock={view.clock} />
  <Keyboard view={question} open={snapshot.screen === "assistant" && Boolean(entry)} clock={view.clock} />
</div>
<!-- Over the home screen or an application. -->
<SettingsMenu view={settings.view} open={settingsOpen} clock={view.clock} />
<Keyboard view={settings.pc.keyboard()} open={settingsOpen && Boolean(settings.entry)} clock={view.clock} />
<Screen view={{ ...phone, path }} open={panels && snapshot.screen === "phone"} clock={view.clock} floating />
<Stats view={stats.view} {path} open={statsOpen} />
<EnginePanel view={engineView} open={engineOpen} />
<UpdateNote bind:this={noteScreen} view={buildNote(snapshot, noteAnswer, t)} open={noteOpen} clock={view.clock} />
<Switcher view={switcher.view} open={switcher.open} preview={(pictures) => void backend.preview(pictures)} />
<RadioLine text={panels && snapshot.screen !== "radio" && !musicShows && !voice ? radio.line() || music.line() : ""} />
<UpdateLine text={homeShows && layer === "" && !snapshot.menu.open && !noteOpen && snapshot.update.status === "ready" ? t.updating.ready(snapshot.update.available) : ""} />
<KeysLine open={device.kind === "keyboard" && snapshot.settings.shortcuts && homeShows && home.tab === "apps" && layer === "" && !snapshot.menu.open && !noteOpen && !tileMenu && !moving && !voice && !sleepNotice && !castNotice} words={t.keys} />
<NoiseShow view={snapshot.menu.black ? undefined : buildNoise(snapshot)} />
<VoicePanel view={voice ?? sleepNotice ?? castNotice ?? noiseNotice ?? card.view} />
<TileMenu menu={tileOptions} open={tileMenu} />
<TileMenu menu={browserPage.menu(t)} open={browserPage.menuOpen && atHome && snapshot.screen === "browser"} />
<PowerMenu {menu} asks={Boolean(confirming) || timing} columns={timing ? timerColumns : confirming ? 2 : powering ? powerColumns : menuColumns} wide={powering && !confirming && !timing} open={snapshot.menu.open && !snapshot.menu.black} />
{#if snapshot.menu.black}<div class="black" data-key="Escape"></div>{/if}
<!-- Over everything: nothing else can be done meanwhile. -->
<div class="front"><Screen view={buildUpdating(snapshot, t)} open={updating} clock={view.clock} /></div>
{#if layer === ""}<div class={["dim", { dimmed: phase === "dim" }]}></div>{/if}
{#if saver && (phase === "saver" || phase === "black")}<Saver name={saver} data={saverData(snapshot, now, t)} />{/if}

<style>
  .front {
    position: fixed;
    inset: 0;
    z-index: 190;
    overflow: hidden;
    pointer-events: none;
  }

  .pages {
    display: contents;
  }

  .home {
    position: absolute;
    inset: 0;
    transition: transform 380ms cubic-bezier(0.22, 1, 0.36, 1);
  }

  /* Above the screen that came from below. */
  .home.left {
    transform: translateY(-100%);
  }

  /* Without a trace of what moved meanwhile. */
  .pages[hidden] {
    display: none;
  }

  .dim {
    position: absolute;
    inset: 0;
    z-index: 200;
    background: black;
    opacity: 0;
    pointer-events: none;
    transition: opacity 250ms ease-out;
  }

  .black {
    position: absolute;
    inset: 0;
    z-index: 220;
    background: black;
    cursor: none;
  }

  .dimmed {
    opacity: 0.88;
  }
</style>
