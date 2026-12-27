<script lang="ts">
  import type { Messages } from "../i18n";
  import Discs from "./Discs.svelte";
  import { barIcons, pauseIcon } from "./icons";
  import { clock, speedText, trackTexts } from "./names";
  import type { BarAction, Session } from "./session.svelte";
  import type { View } from "./types";
  import type { Words } from "./words";

  let { session, view, now, t, words }: {
    session: Session;
    view: View;
    /** The clock of the room, in milliseconds. */
    now: number;
    t: Messages;
    words: Words;
  } = $props();

  const { position } = $derived(session);
  const share = $derived(view.duration > 0 ? position / view.duration : 0);
  const chapter = $derived.by(() => {
    const { chapter: index } = session;
    return index < 0 ? "" : view.chapters[index]!.title || words.chapter(index + 1);
  });
  const facts = $derived([view.paused && t.paused, view.speed !== 1 && speedText(view.speed, t.locale), chapter].filter(Boolean).join(" · "));
  const ends = $derived(new Date(now + session.left * 1000).toLocaleTimeString(t.locale, { hour: "numeric", minute: "2-digit" }));

  function label(action: BarAction): string {
    if (action === "play") return view.paused ? words.bar.play : words.pause;
    if (action === "next" && view.nextTitle) return `${words.bar.next} : ${view.nextTitle}`;
    if (action === "audio") return state(action, trackTexts(view.audios, words, t.locale).get(view.audio)?.name);
    if (action === "subtitles") return state(action, trackTexts(view.subtitles, words, t.locale).get(view.subtitle)?.name ?? words.none);
    return words.bar[action];
  }

  const state = (action: BarAction, value?: string): string => (value ? `${words.bar[action]} : ${value}` : words.bar[action]);
</script>

<h2>{view.title}</h2>
<!-- What a move leads to takes the place of what is around. -->
<div class={["facts", { seeking: session.seeking }]}>
  <p>{facts}</p>
  {#if view.duration > 0}<p>{words.ends(ends)}</p>{/if}
</div>
{#if view.duration > 0}
  <div class={["time", { focused: session.row === "line" }]}>
    <span>{clock(position, view.duration)}</span>
    <div class="line" style:--share={share} role="progressbar" aria-valuenow={Math.round(share * 100)} data-line>
      <div class="track">
        <div class="done"></div>
        {#each view.chapters as { time }, i (i)}
          {#if time > 0 && time < view.duration}<i style:left="{(time / view.duration) * 100}%"></i>{/if}
        {/each}
      </div>
      <b></b>
      {#if session.seeking}<p class="bubble">{clock(position, view.duration)}{#if chapter}<small>{chapter}</small>{/if}</p>{/if}
    </div>
    <span>{clock(view.duration, view.duration)}</span>
  </div>
{/if}
<Discs
  place="buttons"
  items={session.bar.map((action) => ({ id: action, icon: action === "play" && !view.paused ? pauseIcon : barIcons[action], label: label(action) }))}
  focused={session.row === "buttons" ? session.bar.indexOf(session.button) : -1}
/>

<style>
  h2,
  p {
    margin: 0;
  }

  h2 {
    display: -webkit-box;
    max-width: calc(1500 * var(--u));
    overflow: hidden;
    overflow-wrap: anywhere;
    font-size: calc(48 * var(--u));
    font-weight: 700;
    letter-spacing: -0.02em;
    line-height: 1.15;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
  }

  .facts {
    display: flex;
    justify-content: space-between;
    gap: calc(56 * var(--u));
    min-height: calc(44 * var(--u));
    margin-top: calc(10 * var(--u));
    color: var(--ink-soft);
    font-size: calc(32 * var(--u));
    line-height: calc(44 * var(--u));
    white-space: nowrap;
  }

  .facts p:first-child {
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .seeking {
    visibility: hidden;
  }

  .time {
    display: flex;
    align-items: center;
    gap: calc(32 * var(--u));
    margin: calc(20 * var(--u)) 0 0;
    font-size: calc(32 * var(--u));
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }

  /* Taller than what shows: a mouse has to find it. */
  .line {
    position: relative;
    flex: 1;
    height: calc(44 * var(--u));
  }

  .track {
    position: absolute;
    inset: calc(16 * var(--u)) 0;
    border-radius: var(--round-pill);
    overflow: hidden;
    background: color-mix(in oklab, var(--ink) 32%, transparent);
  }

  .focused .track {
    inset: calc(13 * var(--u)) 0;
  }

  .done {
    height: 100%;
    background: var(--key);
    transform: scaleX(var(--share));
    transform-origin: left;
  }

  /* Where a chapter starts, the line is cut. */
  i {
    position: absolute;
    inset: 0 auto;
    width: calc(4 * var(--u));
    margin-left: calc(-2 * var(--u));
    background: var(--ground);
  }

  b {
    position: absolute;
    top: 50%;
    left: calc(100% * var(--share));
    width: calc(24 * var(--u));
    height: calc(24 * var(--u));
    border-radius: 50%;
    background: var(--key);
    translate: -50% -50%;
  }

  .focused b {
    width: calc(40 * var(--u));
    height: calc(40 * var(--u));
    box-shadow: var(--focus-shadow);
  }

  /* From one edge of the line to the other, never past them. */
  .bubble {
    position: absolute;
    bottom: calc(52 * var(--u));
    left: calc(100% * var(--share));
    display: flex;
    align-items: baseline;
    gap: calc(20 * var(--u));
    max-width: 60%;
    box-sizing: border-box;
    padding: calc(6 * var(--u)) calc(26 * var(--u));
    border-radius: var(--round-pill);
    background: var(--key);
    color: var(--key-ink);
    font-size: calc(38 * var(--u));
    font-weight: 750;
    line-height: 1.25;
    white-space: nowrap;
    transform: translateX(calc(-100% * var(--share)));
  }

  small {
    overflow: hidden;
    font-size: calc(30 * var(--u));
    font-weight: 600;
    text-overflow: ellipsis;
  }
</style>
