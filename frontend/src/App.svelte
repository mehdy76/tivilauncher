<script lang="ts">
  import type { Backend } from "./backend";
  import { languages, messagesFor } from "./i18n";
  import PowerMenu from "./PowerMenu.svelte";
  import { layoutFor, layoutNames, type Direction } from "./layouts";
  import { moveInGrid, moveInRow } from "./layouts/grid";
  import { buildJellyfin, buildSettings, buildApps, buildServer, buildTwitch, buildUpdating, settingsOf, step, type Choices, type ServerState } from "./screens/build";
  import Jellyfin from "./screens/Jellyfin.svelte";
  import Keyboard from "./screens/Keyboard.svelte";
  import { keyAt, moveKey, type KeyPlace } from "./screens/keyboard";
  import Screen from "./screens/Screen.svelte";
  import Settings from "./screens/Settings.svelte";
  import Twitch from "./screens/Twitch.svelte";
  import { applyTheme, themeNames } from "./themes";
  import type { Snapshot } from "./types";
  import { buildConfirmation, buildMenu, buildView, menuActions, needsConfirmation } from "./view";

  const twitchColumns = 3;
  const dimAfter = 5 * 60 * 1000;
  const directions: Record<string, Direction> = {
    ArrowLeft: "left",
    ArrowRight: "right",
    ArrowUp: "up",
    ArrowDown: "down",
  };

  const choices: Choices = {
    language: Object.fromEntries(Object.entries(languages).map(([id, { name }]) => [id, name])),
    theme: themeNames,
    layout: layoutNames,
  };

  let { backend, initial }: { backend: Backend; initial: Snapshot } = $props();

  // Only the first value matters: later ones arrive through onChange.
  // svelte-ignore state_referenced_locally
  let snapshot = $state.raw(initial);
  let homeFocused = $state(0);
  // An application may have been hidden.
  const focused = $derived(Math.min(homeFocused, snapshot.apps.length - 1));
  // Lists change by themselves: the focus stays on an entry, not on a place.
  interface Place {
    id: string;
    index: number;
  }
  const start = (): Place => ({ id: "", index: 0 });
  let channel = $state(start());
  let items = $state([start(), start()]);
  let itemRow = $state(0);
  let setting = $state(0);
  let signingOut = $state(false);
  let appSetting = $state(0);
  let address = $state("");
  let key = $state<KeyPlace>({ row: 1, column: 0 });
  let serverState = $state<ServerState>("");
  let menuFocused = $state(0);
  let confirming = $state<"restart" | "shutdown">();
  let now = $state(new Date());
  let dimmed = $state(false);
  let lastInput = Date.now();

  const t = $derived(messagesFor(snapshot.ui.language));
  const layout = $derived(layoutFor(snapshot.ui.layout));
  const view = $derived(buildView(snapshot, focused, now, t));
  const channels = $derived((snapshot.twitch.items ?? []).map((stream) => stream.login));
  const channelIndex = $derived(locate(channels, channel));
  const rows = $derived(
    [snapshot.jellyfin.items.resume, snapshot.jellyfin.items.latest].map((row) => (row ?? []).map((item) => item.id)),
  );
  const itemIndexes = $derived(rows.map((row, i) => locate(row, items[i]!)));
  // An empty row cannot have the focus.
  const row = $derived(rows[itemRow]?.length ? itemRow : Math.max(0, rows.findIndex((ids) => ids.length > 0)));
  const twitch = $derived(buildTwitch(snapshot, channelIndex, t));
  const jellyfin = $derived(buildJellyfin(snapshot, row, itemIndexes, t));
  const settings = $derived(buildSettings(snapshot, choices, setting, signingOut, t));
  const appSettings = $derived(buildApps(snapshot, appSetting, t));
  const server = $derived(buildServer(address, key, serverState, t));
  const menu = $derived(
    confirming ? buildConfirmation(confirming, menuFocused, t) : buildMenu(snapshot.menu.failed, menuFocused, t),
  );
  /** The screen under the focused application, if it has one. */
  const focusedSource = $derived.by(() => {
    const app = snapshot.apps[focused];
    if (app?.view === "twitch") return "twitch";
    return app?.source === "jellyfin" && snapshot.jellyfin.status !== "unconfigured" ? "jellyfin" : undefined;
  });
  const updating = $derived(snapshot.update.status === "installing");
  const starting = $derived(snapshot.apps.some((app) => app.status === "starting"));

  // Before the first paint, which would otherwise have no colours.
  $effect.pre(() => applyTheme(snapshot.ui.theme));
  $effect(() => {
    document.documentElement.lang = t.locale;
  });
  $effect(() => {
    backend.onHome(wake);
    backend.onChange(update);
    void backend.snapshot().then(update); // something may have changed meanwhile
    const timer = setInterval(() => {
      now = new Date();
      dimmed = Date.now() - lastInput >= dimAfter;
    }, 1000);
    void backend.alive();
    backend.onPing(() => void backend.alive());
    return () => clearInterval(timer);
  });

  function locate(ids: string[], place: Place): number {
    const index = ids.indexOf(place.id);
    return index >= 0 ? index : Math.max(0, Math.min(place.index, ids.length - 1));
  }

  function update(next: Snapshot): void {
    if (next.revision < snapshot.revision) return; // arrived late
    if (!next.menu.open) {
      menuFocused = 0;
      confirming = undefined;
    }
    snapshot = next;
  }

  function wake(): boolean {
    const wasDimmed = dimmed;
    lastInput = Date.now();
    dimmed = false;
    return wasDimmed;
  }

  function onkeydown(event: KeyboardEvent): void {
    if (event.altKey || event.ctrlKey || event.metaKey) return;
    const direction = directions[event.key];
    if (snapshot.screen === "server" && !snapshot.menu.open && type(event)) return;
    if (!direction && event.key !== "Enter" && event.key !== "Escape") return;
    event.preventDefault();
    // Like any TV, the first press only wakes the screen.
    if (wake()) return;
    if (updating) {
      // The programs are being replaced: nothing can start.
    } else if (snapshot.menu.open) {
      onmenukey(event, direction);
    } else if (snapshot.screen === "twitch") {
      ontwitchkey(event, direction);
    } else if (snapshot.screen === "jellyfin") {
      onjellyfinkey(event, direction);
    } else if (snapshot.screen === "settings") {
      onsettingskey(event, direction);
    } else if (snapshot.screen === "apps") {
      onappskey(event, direction);
    } else if (snapshot.screen === "server") {
      onserverkey(event, direction);
    } else if (event.key === "Escape") {
      if (starting) void backend.cancel();
    } else if (starting) {
      // One thing at a time: Back cancels, the rest waits.
    } else if (direction === "down" && !event.repeat && focusedSource) {
      void backend.show(focusedSource);
    } else if (direction) {
      homeFocused = layout.move(focused, snapshot.apps.length, direction);
    } else if (!event.repeat) {
      const app = snapshot.apps[focused];
      if (app) void backend.open(app.id);
    }
  }

  function ontwitchkey(event: KeyboardEvent, direction?: Direction): void {
    const opening = snapshot.twitch.player.status === "starting";
    if (event.key === "Escape") {
      void (opening ? backend.cancel() : backend.closeScreen());
    } else if (opening || channels.length === 0) {
      // Only Back does something here.
    } else if (direction) {
      const index = moveInGrid(channelIndex, channels.length, twitchColumns, direction);
      channel = { id: channels[index]!, index };
    } else if (!event.repeat) {
      channel = { id: channels[channelIndex]!, index: channelIndex };
      void backend.watch(channel.id);
    }
  }

  function onjellyfinkey(event: KeyboardEvent, direction?: Direction): void {
    const ids = rows[row]!;
    if (event.key === "Escape") {
      void (starting ? backend.cancel() : backend.closeScreen());
    } else if (starting || ids.length === 0) {
      // Only Back does something here.
    } else if (direction === "up" || direction === "down") {
      const next = direction === "up" ? 0 : 1;
      if (rows[next]!.length > 0) itemRow = next;
    } else {
      const index = direction ? moveInRow(itemIndexes[row]!, ids.length, direction) : itemIndexes[row]!;
      itemRow = row;
      items[row] = { id: ids[index]!, index };
      if (!direction && !event.repeat) void backend.playItem(ids[index]!);
    }
  }

  function onsettingskey(event: KeyboardEvent, direction?: Direction): void {
    const all = settingsOf(snapshot, choices);
    const current = all[setting]!;
    const wasSigningOut = signingOut;
    if (!event.repeat) signingOut = false;
    if (event.key === "Escape") {
      if (!wasSigningOut) void backend.closeScreen();
    } else if (direction === "up" || direction === "down") {
      setting = Math.max(0, Math.min(all.length - 1, setting + (direction === "up" ? -1 : 1)));
    } else if ("values" in current) {
      const value = step(current.values, current.value, direction === "left" ? -1 : 1);
      if (!event.repeat) void backend.setOption(current.id, value);
    } else if ("screen" in current) {
      if (direction || event.repeat) return;
      appSetting = 0;
      address = snapshot.settings.server;
      key = { row: 1, column: 0 };
      serverState = "";
      void backend.show(current.screen);
    } else if ("next" in current) {
      if (current.next && !direction && !event.repeat) void backend.continueUpdate();
    } else if (!direction && !event.repeat) {
      if (current.account === "out") void backend.show(current.id);
      else if (current.account === "in" && wasSigningOut) void backend.signOut(current.id);
      else signingOut = current.account === "in";
    }
  }

  function onappskey(event: KeyboardEvent, direction?: Direction): void {
    const apps = snapshot.settings.apps;
    if (event.key === "Escape") {
      void backend.show("settings");
    } else if (direction === "up" || direction === "down") {
      appSetting = Math.max(0, Math.min(apps.length - 1, appSetting + (direction === "up" ? -1 : 1)));
    } else if (!event.repeat) {
      const { id, hidden } = apps[appSetting]!;
      // The home screen cannot be empty.
      if (hidden || apps.filter((app) => !app.hidden).length > 1) void backend.setAppHidden(id, !hidden);
    }
  }

  /** A real keyboard also works. Reports whether it used the key. */
  function type(event: KeyboardEvent): boolean {
    if (event.altKey || event.ctrlKey || event.metaKey) return false;
    const erases = event.key === "Backspace";
    if (!erases && !/^[\w.:/-]$/.test(event.key)) return false;
    event.preventDefault();
    if (!wake()) edit(erases ? "delete" : event.key);
    return true;
  }

  function edit(what: string): void {
    if (serverState === "checking") return;
    serverState = "";
    address = what === "delete" ? address.slice(0, -1) : address + what;
  }

  function onserverkey(event: KeyboardEvent, direction?: Direction): void {
    const pressed = keyAt(key);
    if (event.key === "Escape") {
      void backend.show("settings");
    } else if (direction) {
      key = moveKey(key, direction);
    } else if (pressed !== "done") {
      if (!event.repeat || pressed === "delete") edit(pressed);
    } else if (!event.repeat && serverState !== "checking") {
      const force = serverState === "unreachable";
      serverState = "checking";
      void backend.setServer(address, force).then(
        // Without an error, the page is about to close.
        (error) => error && (serverState = error),
        () => (serverState = "unsaved"),
      );
    }
  }

  function onmenukey(event: KeyboardEvent, direction?: Direction): void {
    if (event.key === "Escape") {
      if (confirming) leaveConfirmation(confirming);
      else void backend.closeMenu();
    } else if (direction) {
      const step = direction === "up" ? -1 : direction === "down" ? 1 : 0;
      menuFocused = Math.max(0, Math.min(menu.items.length - 1, menuFocused + step));
    } else if (!event.repeat) {
      const { action } = menu.items[menuFocused]!;
      if (!confirming && needsConfirmation(action)) {
        confirming = action;
        menuFocused = 0;
        return;
      }
      if (confirming) leaveConfirmation(confirming);
      if (action === "settings") {
        setting = 0;
        signingOut = false;
        void backend.show("settings");
      } else if (action !== "cancel") {
        void backend.power(action);
      }
    }
  }

  /** Back to the list, where it was. */
  function leaveConfirmation(action: "restart" | "shutdown"): void {
    confirming = undefined;
    menuFocused = menuActions.indexOf(action);
  }
</script>

<svelte:window {onkeydown} onfocus={wake} />

<layout.component {view} />
<Twitch view={twitch} columns={twitchColumns} open={snapshot.screen === "twitch"} clock={view.clock} />
<Jellyfin view={jellyfin} open={snapshot.screen === "jellyfin"} clock={view.clock} />
<Settings view={settings} open={snapshot.screen === "settings"} clock={view.clock} />
<Settings view={appSettings} open={snapshot.screen === "apps"} clock={view.clock} />
<Keyboard view={server} open={snapshot.screen === "server"} clock={view.clock} />
<Screen view={buildUpdating(snapshot, t)} open={updating} clock={view.clock} />
<PowerMenu {menu} open={snapshot.menu.open} />
<div class={["dim", { dimmed }]}></div>

<style>
  .dim {
    position: absolute;
    inset: 0;
    z-index: 200;
    background: black;
    opacity: 0;
    pointer-events: none;
    transition: opacity 250ms ease-out;
  }

  .dimmed {
    opacity: 0.88;
  }
</style>
