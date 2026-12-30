<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { renderSVG } from "uqr";
  import ActionHint from "../ActionHint.svelte";
  import AlertIcon from "../AlertIcon.svelte";
  import { keyNamed } from "../input/buttons";
  import Cap from "../input/Cap.svelte";
  import { device } from "../input/device.svelte";
  import type { Messages } from "../i18n";
  import Tile from "../Tile.svelte";
  import type { Hint } from "../types";
  import Chat from "./Chat.svelte";
  import { followChat, type ChatMessage } from "./irc";
  import type { Rect } from "./geometry";
  import type { Link } from "./link";
  import { maxStreams, Session, shownPictures, tuneSteps, type Arrow, type BarAction, type BreakAction, type Choice, type Kind, type MultiRow, type Stream } from "./session.svelte";
  import { layouts, readSettings, type Layout } from "./settings";
  import { wordsFor } from "./words";

  // Everything above the streams: the chat, the buttons and the messages.
  let { kind, value, chat, t, link, settings, follow = followChat }: {
    kind: Kind;
    value: string;
    chat: boolean;
    t: Messages;
    link: Link;
    /** As they were saved. */
    settings: unknown;
    follow?: typeof followChat;
  } = $props();

  const words = $derived(wordsFor(t.locale));
  const refreshLives = 60_000;
  const refreshShown = 2_000;

  // Only the first values matter: the remote changes them afterwards.
  // svelte-ignore state_referenced_locally
  const session = new Session({
    settings: readSettings(settings),
    chat,
    tell: (id, command) => link.tell(id, command),
    save: (changed) => link.save(changed),
    refresh: () => void refresh(),
    // Without a launcher, there are only the followed channels to choose from.
    add: () => void link.add().then((shown) => !shown && session.browse()),
    leave: () => void link.leave().then((shown) => !shown && link.close()),
    close: () => link.close(),
  });

  let messages = $state.raw<ChatMessage[]>([]);
  let connected = $state(false);
  let pointing: ReturnType<typeof setTimeout> | undefined;

  const main = $derived(session.current);
  // Nothing once it is over: the title would be that of a live that ended.
  const live = $derived(main?.kind === "channel" && main.status !== "ended" ? session.infoOf(main.value) : undefined);
  const showing = $derived(session.panel === "bar" || session.welcome);
  // What is written stops where the chat next to the video starts.
  const column = $derived(session.settings.chat.mode === "beside" && session.chat ? `${session.chat.width * 100}%` : null);
  // The page of the channel has both buttons, and the application of Twitch opens it.
  const code = $derived(session.panel === "phone" && main ? renderSVG(`https://www.twitch.tv/${encodeURIComponent(main.value)}`, { border: 2 }) : "");
  const chatLogin = $derived(session.chatShown && main?.kind === "channel" ? main.value : "");

  async function refresh(): Promise<void> {
    try {
      const { lives, others } = await link.state();
      session.lives = lives;
      session.others = others;
    } catch {
      // The list only gets older.
    }
  }

  onMount(() => {
    session.obey({ kind, value, beside: false });
    link.onWord((word) => {
      if (word.from === "host") hear(word);
      if (word.from === "keys") device.source(word.device);
      if (word.from !== "stream") return;
      const { from: _, id, ...news } = word;
      if (news.status === "opening") {
        sayLoudness(id);
        sayQuality(id);
        if (session.resting) link.tell(id, { do: "rest", resting: true });
      }
      session.report(id, news);
    });
    link.onOrder((order) => {
      void refresh();
      session.obey(order);
    });
    void refresh();
    const timer = setInterval(() => void refresh(), refreshLives);
    return () => clearInterval(timer);
  });

  // While the channel is named, its title and viewers follow what the launcher learns.
  $effect(() => {
    if (!showing) return;
    untrack(() => void refresh());
    const timer = setInterval(() => void refresh(), refreshShown);
    return () => clearInterval(timer);
  });

  function sayLoudness(id: number): void {
    const { ads } = session.settings;
    const heard = id === session.main;
    const muted = !heard || (ads === "off" && session.current?.status === "ad");
    link.tell(id, { do: "sound", muted, low: ads === "low" });
  }

  function sayQuality(id: number): void {
    link.tell(id, { do: "quality", quality: id === session.main ? session.settings.quality : "auto" });
  }

  const wanted = $derived([session.main, session.settings.quality].join());
  $effect(() => {
    void wanted;
    untrack(() => session.streams.forEach(({ id }) => sayQuality(id)));
  });

  const loudness = $derived([session.main, main?.status === "ad", session.settings.ads].join());
  $effect(() => {
    void loudness;
    untrack(() => session.streams.forEach(({ id }) => sayLoudness(id)));
  });

  const parts = $derived.by(() => {
    const { places } = session;
    // The main one first: it goes below the others.
    return session.streams
      .toSorted((a, b) => Number(b.id === session.main) - Number(a.id === session.main) || a.id - b.id)
      .map(({ id, kind, value }) => ({ id, kind, value, ...places.get(id)! }));
  });
  const arranged = $derived(JSON.stringify(parts));
  $effect(() => {
    void arranged;
    untrack(() => parts.length > 0 && link.arrange(parts));
  });

  $effect(() => {
    messages = [];
    connected = false;
    if (chatLogin) {
      return follow(chatLogin, (list, online) => {
        messages = list;
        connected = online;
      });
    }
  });

  // Stroked on a 24 x 24 grid.
  const nextIcon = "M4 8h13 M13.5 4.5 17 8l-3.5 3.5 M20 16H7 M10.5 12.5 7 16l3.5 3.5";
  const addIcon = "M3 5h18v14H3Z M12 9v6 M9 12h6";
  const mutedIcon = "M4 10v4h3l8 4.5v-13L7 10Z M18 10l4 4 M22 10l-4 4";
  const icons: Record<BarAction | "play", string> = {
    pause: "M8.5 5v14 M15.5 5v14",
    play: "M8 5.5v13l10.5-6.5Z",
    multi: "M3 5h18v14H3Z M12 5v14 M3 12h18",
    lives: "M3 5h18v14H3Z M8 9.5h8 M8 14.5h8",
    chat: "M4 5h16v11H11l-4.5 3.5V16H4Z",
    tune: "M4 7h9 M19 7h1 M4 17h1 M11 17h9 M16 4.5v5 M8 14.5v5",
    ads: "M4 10v4h3l8 4.5v-13L7 10Z M18.5 9.5a4 4 0 0 1 0 5",
    quality: "M3 5h18v14H3Z M7 9v6 M7 12h3.5 M10.5 9v6 M14 9v6h1a2.5 3 0 0 0 0-6Z",
    phone: "M12 20 4.7 12.6a4.6 4.6 0 0 1 7.3-5.5 4.6 4.6 0 0 1 7.3 5.5Z",
  };

  /** What is written stops before the ring. */
  const before = (ring: Rect): string => `calc(${ring.x * 100}vw - ${96 + 40} * var(--u))`;
  const arrowIcons: Record<Arrow, string> = { lives: icons.lives, next: nextIcon, chat: icons.chat, hide: icons.chat, options: icons.tune, before: "m15 6-6 6 6 6", after: "m9 6 6 6-6 6", close: "m6 9 6 6 6-6" };

  const stopped = $derived(main?.status === "paused");
  const barIcon = (action: BarAction): string => icons[action === "pause" && stopped ? "play" : action];

  function qualityName(): string {
    const { quality } = session;
    if (!quality || quality.quality === "auto") return words.quality.auto;
    return quality.quality === "best" ? words.quality.best(quality.name) : quality.name;
  }

  function barLabel(action: BarAction): string {
    const { chat, ads } = session.settings;
    if (action === "pause" && stopped) return t.resume;
    const state = {
      multi: session.streams.length > 1 ? words.streams(session.streams.length) : "",
      chat: words.chat[session.chatShown ? chat.mode : "off"],
      ads: words.ads[ads],
      quality: qualityName(),
    }[action as string];
    return state ? `${words.bar[action]} : ${state}` : words.bar[action];
  }

  const breakIcons: Record<BreakAction, string> = { switch: icons.lives, next: nextIcon, return: nextIcon, ads: icons.ads, stay: icons.play };

  function breakLabel(action: BreakAction): string {
    const label = words.breakActions[action];
    if (action === "ads") return `${label} : ${words.ads[session.settings.ads]}`;
    if (action === "next") return `${label} ${session.nameOf(session.following)}`;
    return action === "return" ? `${label} ${session.nameOf(session.returned)}` : label;
  }

  /** What each layout looks like, in percent of a small screen: x, y, width, height. */
  const looks: Record<Layout, number[][]> = {
    full: [[0, 0, 100, 100]],
    corner: [[0, 0, 100, 100], [64, 54, 30, 38]],
    side: [[0, 14, 66, 72], [67, 14, 33, 35], [67, 51, 33, 35]],
    grid: [[0, 0, 50, 50], [50, 0, 50, 50], [0, 50, 50, 50], [50, 50, 50, 50]],
  };

  const list = $derived(new Intl.ListFormat(t.locale));
  const hidden = $derived(session.behind);

  function stateOf({ id, status, started }: Stream): string {
    if (status === "ad") return words.states.ad;
    if (status === "opening" || (status === "loading" && !started)) return words.states.starting;
    if (status !== "playing" && status !== "loading") return words.states.stopped;
    return id === session.main ? words.states.main : words.states.playing;
  }

  const multiKey = $derived.by(() => {
    const { row, layout } = session.multi;
    if (row === "close") return words.multiKeys.close;
    if (row === "layouts") return layouts[layout] === "corner" && session.layout === "corner" ? words.multiKeys.corner : words.multiKeys.lay;
    if (!session.picked) return words.multiKeys.add;
    return session.picked.id === session.main ? words.multiKeys.stay : words.multiKeys.front;
  });

  const compact = (n: number): string => new Intl.NumberFormat(t.locale, { notation: "compact", maximumFractionDigits: 1 }).format(n);
  const facts = $derived(live ? [live.game, t.twitch.viewers(live.viewers, compact(live.viewers))].filter(Boolean).join(" · ") : "");

  const shift = $derived(Math.max(0, Math.min(session.focus.lives, session.choices.length - shownPictures)));
  const tile = ({ login, live, stream }: Choice) => ({
    id: login,
    name: live?.name ?? login,
    title: live?.title ?? "",
    details: stream ? words.onScreen : live ? `${compact(live.viewers)} · ${live.game}` : "",
    image: live?.thumbnail ?? "",
    progress: 0,
  });

  const message = $derived.by((): { title: string; hints: Hint[] } | undefined => {
    if (!main || session.panel) return undefined;
    const back = { button: t.back, label: main.kind === "channel" ? t.twitch.live : words.close };
    if (main.status === "paused") return { title: t.twitch.paused, hints: [{ button: t.ok, label: t.resume }, back] };
    if (main.status === "blocked") return { title: t.twitch.blocked, hints: [{ button: t.ok, label: t.retry }, back] };
    if (main.status !== "ended") return undefined;
    if (main.kind === "channel") return { title: t.twitch.ended, hints: [{ button: t.ok, label: words.others }, back] };
    return { title: words.videoEnded, hints: [back] };
  });
  const timed = $derived(main?.kind === "video" && main.duration > 0 && (session.seeking || (stopped && !session.panel)));
  const tuningLow = $derived((session.chat?.y ?? 0) + (session.chat?.height ?? 0) / 2 > 0.5);

  const time = (seconds: number): string => {
    const s = Math.floor(seconds);
    const two = (n: number) => String(n).padStart(2, "0");
    return `${Math.floor(s / 3600)}:${two(Math.floor(s / 60) % 60)}:${two(s % 60)}`;
  };

  /** What was pressed: once, even when a button also comes as a key. */
  function hear({ key, repeat, pad }: { key: string; repeat: boolean; pad?: boolean }): boolean {
    const press = { key: { Backspace: "Escape", " ": "Enter" }[key] ?? key, repeat };
    if (pad) return device.controller(press) && session.button(key, repeat);
    return !device.key(press) || session.press(key, repeat);
  }

  function onkeydown(event: KeyboardEvent): void {
    if (hear(event)) event.preventDefault();
  }

  function onclick(event: MouseEvent): void {
    device.mouse();
    const named = keyNamed((event.target as Element).closest<HTMLElement>("[data-button]")?.dataset["button"] ?? "");
    if (named === "Enter" || named === "Escape") return void session.press(named, false);
    const place = (event.target as Element).closest<HTMLElement>("[data-i]");
    if (place) {
      session.point(Number(place.dataset["i"]), place.dataset["row"] as MultiRow | undefined);
      session.press("Enter", false);
    } else if (session.panel) session.press("Escape", false);
    else {
      const asked = session.asked(event.clientX / innerWidth, event.clientY / innerHeight);
      if (asked) link.click(asked.id, asked.x, asked.y);
      else session.press("Enter", false);
    }
  }

  function oncontextmenu(event: MouseEvent): void {
    event.preventDefault();
    device.mouse();
    session.press("Escape", false);
  }

  function onpointermove({ movementX, movementY }: PointerEvent): void {
    device.moved(movementX, movementY);
    document.documentElement.classList.add("pointing");
    clearTimeout(pointing);
    pointing = setTimeout(() => document.documentElement.classList.remove("pointing"), 3000);
  }

  function onresize(): void {
    // Hidden while the launcher makes the player a small picture.
    if (innerWidth > 0) session.screen = { width: innerWidth, height: innerHeight };
  }
  onresize();
</script>

<svelte:window {onkeydown} {onclick} {oncontextmenu} {onpointermove} {onresize} />

{#snippet who()}
  <div class="who">
    <h2>{session.nameOf(main)}</h2>
    {#if live?.title}<p class="title">{live.title}</p>{/if}
    {#if live}
      <p class="facts"><span class="mark">{t.twitch.live}</span>{facts}</p>
    {/if}
  </div>
{/snippet}

{#snippet keys(ring: Rect)}
  <ul class="ring" style:left="{ring.x * 100}%" style:top="{ring.y * 100}%">
    {#each Object.entries(session.arrows) as [key, arrow] (key)}
      <li class={[key, { idle: !arrow }]}>
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d={arrow ? arrowIcons[arrow] : "m15 6-6 6 6 6"} /></svg>
        {#if arrow}{words.arrows[arrow]}{/if}
      </li>
    {/each}
    <li class="ok"><Cap name={t.ok} small /></li>
  </ul>
{/snippet}

{#if session.chat}
  <Chat
    {messages}
    note={connected ? "" : words.connecting}
    rect={session.chat}
    text={session.settings.chat.text}
    ground={session.settings.chat.ground}
    over={session.settings.chat.mode === "over"}
    tuning={session.panel === "tune"}
  />
{/if}

{#if session.streams.length > 1 && session.layout === "grid" && (session.panel || session.welcome)}
  {const heard = $derived(session.places.get(session.main)!)}
  <div class="heard" style:left="{heard.x * 100}%" style:top="{heard.y * 100}%" style:width="{heard.width * 100}%" style:height="{heard.height * 100}%"></div>
{/if}

{#if session.notice}
  <p class="notice" role="status">
    {#if session.notice.what !== "coming" && session.notice.what !== "adOver"}<AlertIcon />{/if}{words.notices[session.notice.what](session.notice.name)}
  </p>
{/if}

{#if hidden.length > 0 && (session.panel === "bar" || session.welcome) && !session.notice}
  <p class="notice"><svg viewBox="0 0 24 24" aria-hidden="true"><path d={mutedIcon} /></svg>{words.goesOn(list.format(hidden.map((one) => session.nameOf(one))), hidden.length)}</p>
{/if}

{#if message || timed}
  <section class="message" style:right={column}>
    <h1>{message?.title ?? ""}</h1>
    {#if timed}<ActionHint action={{ button: "◀ ▶", label: "30 s" }} />{#if device.pad}<ActionHint action={{ button: "LT", label: "" }} /><ActionHint action={{ button: "RT", label: "2 min" }} />{/if}{/if}
    {#each message?.hints ?? [] as hint (hint.button)}<ActionHint action={hint} />{/each}
    {#if timed && main}
      <div class="times">
        <span>{time(main.position)}</span>
        <progress max={main.duration} value={main.position}></progress>
        <span>{time(main.duration)}</span>
      </div>
    {/if}
  </section>
{:else if session.welcome && !session.panel && main?.kind === "channel"}
  {const ring = $derived(session.ring)}
  <section class="message" style:right={column}>
    <!-- What is written stops where the ring starts, if it is as low. -->
    <div class="room" style:max-width={ring && ring.y + ring.height > 0.8 ? before(ring) : null}>{@render who()}</div>
  </section>
  {#if ring}{@render keys(ring)}{/if}
{/if}

{#if session.panel === "bar"}
  {const ring = $derived(main?.kind === "channel" ? session.ring : undefined)}
  <section class="bar" style:right={column}>
    <div style:max-width={ring ? before(ring) : null}>{@render who()}</div>
    <ul>
      {#each session.bar as action, i (action)}
        {const focused = $derived(i === Math.min(session.focus.bar, session.bar.length - 1))}
        <li class={{ focused }} aria-current={focused} data-i={i}>
          <span class="disc"><svg viewBox="0 0 24 24" aria-hidden="true"><path d={barIcon(action)} /></svg></span>
          <span class="label">{barLabel(action)}</span>
        </li>
      {/each}
    </ul>
  </section>
  {#if ring}{@render keys(ring)}{/if}
{:else if session.panel === "break" || session.panel === "over"}
  <section class="bar break" style:right={column}>
    <h2>{session.panel === "over" ? words.over(session.nameOf(session.returned)) : words.break}</h2>
    <ul>
      {#each session.breakActions as action, i (action)}
        {const focused = $derived(i === Math.min(session.focus.break, session.breakActions.length - 1))}
        <li class={{ focused }} aria-current={focused} data-i={i}>
          <span class="disc"><svg viewBox="0 0 24 24" aria-hidden="true"><path d={breakIcons[action]} /></svg></span>
          <span class="label">{breakLabel(action)}</span>
        </li>
      {/each}
    </ul>
  </section>
{:else if session.panel === "multi"}
  {const { row, layout, stream } = $derived(session.multi)}
  <section class="lives">
    <div class="layouts">
      <h2>{words.multi}</h2>
      {#if session.streams.length > 1}
        {#each layouts as name, i (name)}
          {const focused = $derived(row === "layouts" && i === layout)}
          <span class={{ focused, used: name === session.layout }} aria-current={focused} data-row="layouts" data-i={i}>
            <i>{#each looks[name] as [x, y, width, height], n (n)}<b style="left: {x}%; top: {y}%; width: {width}%; height: {height}%"></b>{/each}</i>{words.layouts[name]}
          </span>
        {/each}
      {/if}
    </div>
    <ol>
      {#each session.streams as one, i (one.id)}
        {const live = $derived(session.infoOf(one.value))}
        <li aria-current={row !== "layouts" && i === stream} data-row="streams" data-i={i}>
          <Tile tile={{ id: one.value, name: session.nameOf(one), title: live?.title ?? "", details: stateOf(one), image: live?.thumbnail ?? "", progress: 0 }} focused={row !== "layouts" && i === stream} />
        </li>
      {/each}
      {#if session.hasRoom}
        {const focused = $derived(row === "streams" && !session.picked)}
        <li class={["add", { focused }]} aria-current={focused} data-row="streams" data-i={session.streams.length}>
          <div><svg viewBox="0 0 24 24" aria-hidden="true"><path d={addIcon} /></svg></div>
          <h3>{words.add}</h3>
          <p>{words.room(maxStreams - session.streams.length)}</p>
        </li>
      {/if}
    </ol>
    <div class="offers">
      <ActionHint action={{ button: t.ok, label: multiKey }} />
      {#if session.streams.length > 1 && session.picked && row !== "layouts"}
        <span class={{ focused: row === "close" }} aria-current={row === "close"} data-row="close" data-i="0">{words.multiKeys.close}</span>
      {/if}
      <ActionHint action={{ button: t.back, label: words.done }} />
    </div>
  </section>
{:else if session.panel === "lives" || session.panel === "choice"}
  <section class="lives">
    <h2>{words.lives}</h2>
    <ol style:--shift={shift}>
      {#each session.choices as choice, i (choice.login)}
        {const focused = $derived(i === Math.min(session.focus.lives, session.choices.length - 1))}
        <li class={{ aside: session.panel === "choice" && !focused }} aria-current={focused} data-i={session.panel === "lives" ? i : undefined}>
          <Tile tile={tile(choice)} {focused} />
        </li>
      {/each}
    </ol>
    <div class="offers">
      {#if session.panel === "choice"}
        {#each session.offers as offer, i (offer)}
          <span class={{ focused: i === session.focus.choice }} aria-current={i === session.focus.choice} data-i={i}>{words.offers[offer]}</span>
        {/each}
      {:else}
        {#if session.choices.every(({ stream }) => stream)}<p>{words.nobody}</p>{/if}
        {#if session.choices.length > 0}<ActionHint action={{ button: t.ok, label: words.choose }} />{/if}
        <ActionHint action={{ button: words.up, label: words.all }} />
        <ActionHint action={{ button: t.back, label: words.close }} />
      {/if}
    </div>
  </section>
{:else if session.panel === "tune"}
  <section class={["tune", { top: tuningLow }]}>
    <ol>
      {#each tuneSteps as step (step)}
        <li class={{ focused: step === session.tuning }} aria-current={step === session.tuning}>{words.tune[step]}</li>
      {/each}
    </ol>
    <ActionHint action={{ button: "◀ ▲ ▼ ▶", label: words.tuneKeys[session.tuning] }} />
    <ActionHint action={{ button: t.ok, label: session.tuning === tuneSteps.at(-1) ? words.done : words.next }} />
  </section>
{:else if code}
  <section class="phone" style:right={column}>
    <div class="code">{@html code}</div>
    <div>
      <h2>{session.nameOf(main)}</h2>
      <p>{words.phone}</p>
      <ActionHint action={{ button: t.back, label: words.close }} />
    </div>
  </section>
{/if}

<style>
  :global(html.overlay),
  :global(html.overlay body) {
    background: transparent;
  }

  section,
  .notice,
  .ring,
  .heard {
    position: absolute;
    z-index: 2;
    color: var(--ink);
    animation: enter 200ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  @keyframes enter {
    from {
      opacity: 0;
      transform: translateY(calc(40 * var(--u)));
    }
  }

  .heard {
    z-index: 1;
    box-sizing: border-box;
    border: calc(7 * var(--u)) solid var(--ink);
    pointer-events: none;
    animation: none;
  }

  h1,
  h2,
  p,
  ul,
  ol {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .notice {
    top: calc(54 * var(--u));
    left: calc(96 * var(--u));
    display: flex;
    align-items: center;
    gap: calc(18 * var(--u));
    padding: calc(20 * var(--u)) calc(36 * var(--u));
    border-radius: var(--round-pill);
    background: color-mix(in oklch, var(--ground) 92%, transparent);
    font-size: calc(32 * var(--u));
    font-weight: 600;
  }

  .message,
  .bar {
    inset: auto 0 0;
    background: linear-gradient(transparent, oklch(0 0 0 / 0.85) 60%);
  }

  .message {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: calc(36 * var(--u)) calc(56 * var(--u));
    padding: calc(140 * var(--u)) calc(96 * var(--u)) calc(64 * var(--u));
  }

  h1 {
    margin-right: auto;
    font-size: calc(56 * var(--u));
    font-weight: 700;
    letter-spacing: -0.02em;
  }

  h2 {
    font-size: calc(48 * var(--u));
    font-weight: 700;
    letter-spacing: -0.02em;
    line-height: 1.15;
  }

  /* A line of its own: the title needs the whole width. */
  .who {
    flex-basis: 100%;
    min-width: 0;
    text-shadow: 0 calc(2 * var(--u)) calc(12 * var(--u)) oklch(0 0 0 / 0.9);
  }

  .title {
    display: -webkit-box;
    max-width: calc(1500 * var(--u));
    margin-top: calc(8 * var(--u));
    overflow: hidden;
    overflow-wrap: anywhere;
    font-size: calc(36 * var(--u));
    line-height: 1.3;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
  }

  .facts {
    display: flex;
    align-items: center;
    gap: calc(20 * var(--u));
    margin-top: calc(14 * var(--u));
    color: var(--ink-soft);
    font-size: calc(32 * var(--u));
    white-space: nowrap;
  }

  /* A word and a dot, not only a colour. */
  .mark {
    display: flex;
    align-items: center;
    gap: calc(12 * var(--u));
    padding: calc(2 * var(--u)) calc(18 * var(--u));
    border-radius: calc(999 * var(--u));
    background: oklch(0 0 0 / 0.6);
    color: var(--ink);
    font-size: calc(30 * var(--u));
    font-weight: 700;
  }

  .mark::before {
    width: calc(14 * var(--u));
    height: calc(14 * var(--u));
    border-radius: 50%;
    background: oklch(0.65 0.23 25);
    content: "";
  }

  .room {
    flex: 1;
    min-width: 0;
    min-height: calc(230 * var(--u));
    align-content: end;
  }

  .ring {
    box-sizing: border-box;
    width: calc(288 * var(--u));
    height: calc(288 * var(--u));
    border-radius: 50%;
    background: linear-gradient(color-mix(in oklab, color-mix(in oklab, var(--ground) 84%, var(--ink)) 74%, transparent), color-mix(in oklab, color-mix(in oklab, var(--ground) 94%, var(--ink)) 74%, transparent));
    box-shadow: 0 0 0 calc(2 * var(--u)) var(--line), inset 0 calc(2 * var(--u)) calc(2 * var(--u)) oklch(1 0 0 / 0.18), 0 calc(14 * var(--u)) calc(36 * var(--u)) oklch(0 0 0 / 0.55);
    pointer-events: none;
  }

  .ring li {
    position: absolute;
    display: grid;
    justify-items: center;
    gap: calc(4 * var(--u));
    width: calc(108 * var(--u));
    font-size: calc(22 * var(--u));
    font-weight: 650;
    line-height: 1.2;
    white-space: nowrap;
    translate: -50% -50%;
  }

  .ring svg {
    width: calc(30 * var(--u));
    height: calc(30 * var(--u));
  }

  .ring .up { left: 50%; top: 18%; }
  .ring .down { left: 50%; top: 82%; }
  .ring .left { left: 19.5%; top: 50%; }
  .ring .right { left: 80.5%; top: 50%; }
  .ring .idle { opacity: 0.35; }

  .ring .ok {
    left: 50%;
    top: 50%;
    align-content: center;
    width: calc(62 * var(--u));
    height: calc(62 * var(--u));
    border-radius: 50%;
    background: var(--key);
    color: var(--key-ink);
    font-size: calc(25 * var(--u));
    font-weight: 750;
  }

  .times {
    display: flex;
    flex-basis: 100%;
    align-items: center;
    gap: calc(32 * var(--u));
    font-size: calc(32 * var(--u));
    font-variant-numeric: tabular-nums;
  }

  progress {
    flex: 1;
    height: calc(12 * var(--u));
    appearance: none;
    border: 0;
    border-radius: var(--round-pill);
    overflow: hidden;
    background: color-mix(in oklab, var(--ink) 25%, transparent);
  }

  progress::-webkit-progress-bar {
    background: transparent;
  }

  progress::-webkit-progress-value {
    background: var(--key);
  }

  .bar {
    padding: calc(160 * var(--u)) calc(96 * var(--u)) calc(116 * var(--u));
  }

  .bar ul {
    display: flex;
    gap: calc(32 * var(--u));
    margin-top: calc(32 * var(--u));
  }

  .bar li {
    position: relative;
  }

  .disc {
    display: grid;
    place-items: center;
    width: calc(104 * var(--u));
    height: calc(104 * var(--u));
    border-radius: var(--round-pill);
    background: color-mix(in oklab, var(--ink) 14%, transparent);
    transition: transform var(--move, 200ms);
  }

  .bar .focused .disc {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
    transform: scale(1.1);
  }

  svg {
    width: calc(48 * var(--u));
    height: calc(48 * var(--u));
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  /* Only of the focused button: it says what the icon does not. */
  .label {
    position: absolute;
    top: calc(122 * var(--u));
    left: 0;
    font-size: calc(32 * var(--u));
    font-weight: 600;
    white-space: nowrap;
    visibility: hidden;
  }

  .focused .label {
    visibility: visible;
  }

  .lives {
    inset: auto 0 0;
    padding: calc(40 * var(--u)) calc(96 * var(--u)) calc(54 * var(--u));
    overflow: hidden;
    background: color-mix(in oklch, var(--ground) 94%, transparent);
  }

  .lives h2 {
    font-size: calc(40 * var(--u));
  }

  .layouts {
    display: flex;
    align-items: center;
    gap: calc(24 * var(--u));
  }

  .layouts h2 {
    margin-right: calc(24 * var(--u));
  }

  .layouts > span {
    display: flex;
    align-items: center;
    gap: calc(22 * var(--u));
    padding: calc(14 * var(--u)) calc(28 * var(--u)) calc(14 * var(--u)) calc(16 * var(--u));
    border-radius: var(--round-row);
    background: color-mix(in oklab, var(--ink) 9%, transparent);
    font-size: calc(34 * var(--u));
    font-weight: 650;
    white-space: nowrap;
  }

  .layouts .used {
    box-shadow: inset 0 0 0 calc(4 * var(--u)) var(--ink-soft);
  }

  .layouts .focused {
    background: var(--key);
    color: var(--key-ink);
  }

  .layouts i {
    position: relative;
    width: calc(96 * var(--u));
    height: calc(54 * var(--u));
  }

  .layouts b {
    position: absolute;
    box-sizing: border-box;
    border: calc(3 * var(--u)) solid currentColor;
    border-radius: calc(5 * var(--u));
  }

  /* The main one. */
  .layouts b:first-child {
    background: color-mix(in oklab, currentColor 40%, transparent);
  }

  .add {
    color: var(--ink-soft);
  }

  .add div {
    display: grid;
    place-items: center;
    aspect-ratio: 16 / 9;
    border-radius: var(--round-tile);
    background: color-mix(in oklab, var(--ink) 9%, transparent);
    outline: var(--ring-width) solid transparent;
    outline-offset: var(--ring-gap);
  }

  .add svg {
    width: calc(90 * var(--u));
    height: calc(90 * var(--u));
  }

  .add h3 {
    margin-top: calc(22 * var(--u));
    font-size: calc(34 * var(--u));
    font-weight: 700;
    line-height: 1.2;
  }

  .add p {
    font-size: calc(28 * var(--u));
  }

  .add.focused {
    color: var(--ink);
  }

  .add.focused div {
    outline-color: var(--key);
    box-shadow: var(--focus-shadow);
  }

  .lives ol {
    display: flex;
    gap: calc(42 * var(--u));
    margin-top: calc(32 * var(--u));
    transform: translateX(calc(var(--shift) * -442 * var(--u)));
    transition: transform 240ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  .lives li {
    flex: none;
    width: calc(400 * var(--u));
    --hue: 325;
    transition: opacity 200ms;
  }

  .aside {
    opacity: 0.35;
  }

  .offers {
    display: flex;
    align-items: center;
    gap: calc(28 * var(--u));
    height: calc(84 * var(--u));
    margin-top: calc(28 * var(--u));
    font-size: calc(32 * var(--u));
  }

  .offers p {
    color: var(--ink-soft);
  }

  .offers > span[data-i] {
    padding: 0 calc(40 * var(--u));
    border-radius: var(--round-row);
    background: color-mix(in oklab, var(--ink) 9%, transparent);
    color: var(--ink-soft);
    font-size: calc(36 * var(--u));
    font-weight: 600;
    line-height: calc(84 * var(--u));
    white-space: nowrap;
  }

  .offers > span.focused {
    background: var(--key);
    color: var(--key-ink);
    font-weight: 700;
  }

  .tune {
    right: calc(96 * var(--u));
    bottom: calc(54 * var(--u));
    left: calc(96 * var(--u));
    display: flex;
    align-items: center;
    gap: calc(56 * var(--u));
    padding: calc(24 * var(--u)) calc(36 * var(--u));
    border-radius: var(--round-row);
    background: color-mix(in oklch, var(--ground) 94%, transparent);
  }

  .phone {
    inset: auto 0 0;
    display: flex;
    align-items: center;
    gap: calc(56 * var(--u));
    padding: calc(48 * var(--u)) calc(96 * var(--u)) calc(54 * var(--u));
    background: color-mix(in oklch, var(--ground) 94%, transparent);
  }

  .phone > :last-child {
    display: grid;
    justify-items: start;
    gap: calc(20 * var(--u));
    min-width: 0;
    overflow-wrap: anywhere;
  }

  .phone p {
    max-width: calc(800 * var(--u));
    font-size: calc(36 * var(--u));
    line-height: 1.35;
  }

  /* Phones need dark modules on a light ground. */
  .code {
    flex: none;
    width: calc(400 * var(--u));
    height: calc(400 * var(--u));
    border-radius: var(--round-row);
    background: oklch(0.95 0.012 90);
    overflow: hidden;
  }

  .code :global(svg) {
    display: block;
    width: 100%;
    height: 100%;
    mix-blend-mode: multiply;
  }

  .tune.top {
    top: calc(54 * var(--u));
    bottom: auto;
  }

  .tune ol {
    display: flex;
    gap: calc(12 * var(--u));
    margin-right: auto;
  }

  .tune li {
    padding: calc(14 * var(--u)) calc(30 * var(--u));
    border-radius: var(--round-row);
    color: var(--ink-soft);
    font-size: calc(34 * var(--u));
    font-weight: 600;
  }

  .tune .focused {
    background: var(--key);
    color: var(--key-ink);
  }
</style>
