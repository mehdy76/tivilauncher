<script lang="ts">
  import { onMount } from "svelte";
  import ActionHint from "../ActionHint.svelte";
  import AlertIcon from "../AlertIcon.svelte";
  import type { Messages } from "../i18n";
  import { keyNamed } from "../input/buttons";
  import { device } from "../input/device.svelte";
  import type { Hint } from "../types";
  import Bar from "./Bar.svelte";
  import Discs from "./Discs.svelte";
  import { barIcons, endIcons, pauseIcon } from "./icons";
  import type { Link } from "./link";
  import { clock } from "./names";
  import Panel from "./Panel.svelte";
  import { countdownFrom, defaults, Session } from "./session.svelte";
  import type { Settings, View } from "./types";
  import { wordsFor } from "./words";

  // Everything above the video. Nothing, as long as it plays by itself.
  let { t, link, start }: { t: Messages; link: Link; start?: { view: View; settings: Settings } } = $props();

  const words = $derived(wordsFor(t.locale));

  // Only the first values matter: the remote changes them afterwards.
  // svelte-ignore state_referenced_locally
  const session = new Session({
    settings: start?.settings ?? defaults,
    send: (order) => link.send(order),
    save: (settings) => link.save(settings),
    refresh: () => void refresh(),
    leave: () => void link.leave().then((shown) => !shown && link.close()),
    close: () => link.close(),
  });

  // svelte-ignore state_referenced_locally
  let small = $state(link.small());
  let now = $state(Date.now());
  /** What is written at the bottom, without the shade above it. */
  let bottom = $state<HTMLElement>();
  let bottomHeight = $state(0);
  let pointing: ReturnType<typeof setTimeout> | undefined;

  const { view } = $derived(session);
  const error = $derived(view?.error ? words.errors[view.error] : undefined);

  async function refresh(): Promise<void> {
    const { settings } = session;
    const news = await link.state().catch(() => undefined);
    // What was just changed here is newer.
    if (news && session.settings === settings) session.settings = news.settings;
  }

  onMount(() => {
    if (start) session.report(start.view);
    link.onView(start?.view.serial ?? 0, (view) => session.report(view));
    link.onWord((word) => {
      if (word.from === "host") hear(word);
      if (word.from === "keys") device.source(word.device);
    });
  });

  // The time only goes on where one sees it.
  $effect(() => {
    if (!session.panel || small) return;
    const tick = () => {
      session.tick();
      now = Date.now();
    };
    tick();
    const timer = setInterval(tick, 250);
    return () => clearInterval(timer);
  });

  // The subtitles go above what is written. Where it stands, not where its arrival shows it.
  const covered = $derived.by(() => {
    if (!bottom || bottomHeight === 0) return 0;
    // The upper half of the shade is too light to matter.
    const top = (bottom.offsetParent as HTMLElement).offsetTop + bottom.offsetTop / 2;
    return Math.max(0, 1 - top / innerHeight);
  });
  $effect(() => link.cover(Math.round(covered * 1000) / 1000, session.panel === "subtitles"));

  const greeting = $derived.by((): Hint[] => [
    ...(view && view.resumed > 0 ? [{ button: words.up, label: words.restart }] : []),
    { button: t.ok, label: words.pause },
    // The triggers, which nobody would guess, rather than the arrows: there is one line.
    ...(device.pad ? [{ button: "LT", label: "" }, { button: "RT", label: words.far }] : [{ button: "◀ ▶", label: words.seek }]),
    { button: t.down, label: words.menus },
    { button: t.back, label: words.shrink },
  ]);

  const remedy = $derived({ retry: t.retry, next: words.bar.next, none: "" }[session.remedy ?? "none"]);

  /** What was pressed: once, even when a button also comes as a key. */
  function hear({ key, repeat, pad }: { key: string; repeat: boolean; pad?: boolean }): boolean {
    const press = { key: { Backspace: "Escape", " ": "Enter" }[key] ?? key, repeat };
    if (pad) return device.controller(press) && session.padButton(key, repeat);
    return !device.key(press) || session.press(key, repeat);
  }

  function onkeydown(event: KeyboardEvent): void {
    if (hear(event)) event.preventDefault();
  }

  function onclick(event: MouseEvent): void {
    device.mouse();
    const target = event.target as Element;
    const place = target.closest<HTMLElement>("[data-place]");
    const line = target.closest("[data-line]");
    const named = keyNamed(target.closest<HTMLElement>("[data-button]")?.dataset["button"] ?? "");
    if (place) {
      session.point(place.dataset["place"] as "buttons" | "rows" | "end", Number(place.dataset["i"]));
      session.press(target.closest<HTMLElement>("[data-step]")?.dataset["step"] ?? "Enter", false);
    } else if (line) {
      const { left, width } = line.getBoundingClientRect();
      session.pointLine((event.clientX - left) / width);
    } else if (named) session.press(named, false);
    else if (target.closest("section") || view?.error || view?.ended) return; // beside a button
    else session.press(session.panel ? "Escape" : "Enter", false);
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
    if (innerWidth === 0) return;
    small = link.small();
    if (small) session.shrink();
  }
</script>

<svelte:window {onkeydown} {onclick} {oncontextmenu} {onpointermove} {onresize} />

{#if small}
  <!-- Words would be too small to read. -->
  {#if error || view?.ended}
    <div class="sign">
      {#if error}<AlertIcon />{:else}<svg viewBox="0 0 24 24" aria-hidden="true"><path d={barIcons.restart} /></svg>{/if}
    </div>
  {/if}
{:else if view && error}
  <section class="error" role="alert">
    <h1>{error.title}</h1>
    <p class="name">{view.title}</p>
    <p>{error.text}</p>
    <div class="hints">
      {#if remedy}<ActionHint action={{ button: t.ok, label: remedy }} />{/if}
      <ActionHint action={{ button: t.back, label: words.end.back }} />
    </div>
  </section>
{:else if view?.ended}
  <section class="end">
    {#if session.going || session.countdown > 0}
      <p class="soft">{words.upNext}</p>
      <h1>{view.nextTitle || words.bar.next}</h1>
      <div class="hints" role="status">
        {#if session.going}
          <p>{words.loading}</p>
        {:else}
          <p class="count">{words.startsIn(session.countdown)}<i style:--total="{countdownFrom}s"></i></p>
          <ActionHint action={{ button: t.ok, label: words.now }} />
          <ActionHint action={{ button: t.back, label: t.cancel }} />
        {/if}
      </div>
    {:else}
      <p class="soft">{words.ended}</p>
      <h1>{view.title}</h1>
      <Discs
        place="end"
        items={session.endActions.map((action) => ({ id: action, icon: endIcons[action], label: action === "next" && view.nextTitle ? `${words.end.next} : ${view.nextTitle}` : words.end[action] }))}
        focused={session.end}
      />
    {/if}
  </section>
{:else if view}
  {#if session.sheet}
    <Panel {session} sheet={session.sheet} {view} {t} {words} />
  {:else if session.panel === "bar"}
    <section class="low"><div bind:this={bottom} bind:offsetHeight={bottomHeight}><Bar {session} {view} {now} {t} {words} /></div></section>
  {:else if session.welcome}
    <section class="low">
      <div bind:this={bottom} bind:offsetHeight={bottomHeight}>
        <h1>{view.title}</h1>
        {#if view.resumed > 0}<p class="soft">{words.resumed(clock(view.resumed, view.duration))}</p>{/if}
        <div class="hints small">{#each greeting as hint (hint.button)}<ActionHint action={hint} />{/each}</div>
      </div>
    </section>
  {:else if view.paused}
    <p class="notice" role="status"><svg viewBox="0 0 24 24" aria-hidden="true"><path d={pauseIcon} /></svg>{t.paused}</p>
  {/if}
  {#if session.waiting}
    <p class={["notice", "waiting", { aside: session.sheet }]} role="status"><i></i>{words[session.waiting]}</p>
  {/if}
{/if}

<div class={["shade", { dim: session.dim && !small }]}></div>

<style>
  :global(html.overlay),
  :global(html.overlay body) {
    background: transparent;
  }

  section,
  .notice,
  .sign {
    position: absolute;
    z-index: 2;
    color: var(--ink);
  }

  .low,
  .end,
  .notice {
    animation: enter 200ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  @keyframes enter {
    from {
      opacity: 0;
      transform: translateY(calc(40 * var(--u)));
    }
  }

  h1,
  p {
    margin: 0;
  }

  h1 {
    display: -webkit-box;
    max-width: calc(1500 * var(--u));
    overflow: hidden;
    overflow-wrap: anywhere;
    font-size: calc(56 * var(--u));
    font-weight: 700;
    letter-spacing: -0.02em;
    line-height: 1.15;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
  }

  p {
    font-size: calc(36 * var(--u));
    line-height: 1.35;
  }

  .soft {
    color: var(--ink-soft);
  }

  /* Dark enough behind the words over a white picture too. */
  .low,
  .end {
    inset: auto 0 0;
    padding: calc(120 * var(--u)) calc(96 * var(--u)) calc(54 * var(--u));
    background: linear-gradient(transparent, oklch(0 0 0 / 0.12) calc(36 * var(--u)), oklch(0 0 0 / 0.42) calc(74 * var(--u)), oklch(0 0 0 / 0.8) calc(120 * var(--u)), oklch(0 0 0 / 0.92));
  }

  /* The last picture has nothing to say any more. */
  .end {
    inset: 0;
    display: flex;
    flex-direction: column;
    justify-content: end;
    background: linear-gradient(oklch(0 0 0 / 0.6), oklch(0 0 0 / 0.92) 60%);
  }

  .end h1 {
    margin: calc(8 * var(--u)) 0 calc(12 * var(--u));
  }

  .error {
    inset: 0;
    display: flex;
    flex-direction: column;
    justify-content: center;
    padding: 0 calc(200 * var(--u));
    background: var(--ground);
  }

  .error h1 {
    font-family: var(--display);
    font-size: calc(80 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    text-transform: var(--display-case);
  }

  .error p {
    max-width: calc(1300 * var(--u));
    margin-top: calc(28 * var(--u));
    font-size: calc(40 * var(--u));
  }

  .error .name {
    overflow: hidden;
    color: var(--ink-soft);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .hints {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: calc(28 * var(--u)) calc(56 * var(--u));
    min-height: calc(66 * var(--u));
  }

  .end .hints {
    margin-top: calc(28 * var(--u));
  }

  .error .hints {
    margin-top: calc(72 * var(--u));
  }

  .small {
    margin-top: calc(32 * var(--u));
  }

  .small :global(.hint) {
    font-size: calc(32 * var(--u));
  }

  /* The bar empties in the time that is left. */
  .count {
    position: relative;
    min-width: calc(220 * var(--u));
    padding-bottom: calc(16 * var(--u));
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }

  .count i {
    position: absolute;
    inset: auto 0 0;
    height: calc(8 * var(--u));
    border-radius: var(--round-pill);
    background: var(--key);
    transform-origin: left;
    animation: empty var(--total) linear forwards;
  }

  @keyframes empty {
    to {
      transform: scaleX(0);
    }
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
    line-height: 1.25;
  }

  .notice svg {
    width: calc(40 * var(--u));
    height: calc(40 * var(--u));
  }

  svg {
    fill: none;
    stroke: currentColor;
    stroke-width: 2.2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  /* In the middle of the picture, or of what the panel leaves of it. */
  .waiting {
    top: 42%;
    left: 50%;
    translate: -50% -50%;
  }

  .aside {
    left: calc(50% - 430 * var(--u));
  }

  .waiting i {
    box-sizing: border-box;
    width: calc(40 * var(--u));
    height: calc(40 * var(--u));
    border: calc(6 * var(--u)) solid color-mix(in oklab, currentColor 30%, transparent);
    border-top-color: currentColor;
    border-radius: 50%;
    animation: turn 1s linear infinite;
  }

  @keyframes turn {
    to {
      transform: rotate(1turn);
    }
  }

  .sign {
    inset: 0;
    display: grid;
    place-items: center;
    background: oklch(0 0 0 / 0.6);
  }

  .sign :global(svg) {
    width: 26vh;
    height: 26vh;
  }

  /* What stands still for long would mark an OLED screen. */
  .shade {
    position: absolute;
    inset: 0;
    z-index: 5;
    background: black;
    opacity: 0;
    pointer-events: none;
    transition: opacity 400ms;
  }

  .dim {
    opacity: 0.65;
    transition-duration: 2s;
  }
</style>
