<script lang="ts">
  import AlertIcon from "../AlertIcon.svelte";
  import Phrase from "../input/Phrase.svelte";
  import Keys from "./Keys.svelte";
  import { clock, type MenuAction, type Session } from "./session.svelte";

  let { session }: { session: Session } = $props();
  const { w } = $derived(session);
  const { scene } = $derived(session);
  const { bar } = $derived(scene);
  let text = $state<HTMLElement>();

  // Stroked on a 24 x 24 grid.
  const icons: Record<MenuAction, string> = {
    back: "M15 5l-7 7 7 7",
    forward: "M9 5l7 7-7 7",
    reload: "M19 12a7 7 0 1 1-2-5l2 2 M19 4v5h-5",
    address: "M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14Z M16 16l4.5 4.5",
    keep: "M12 4l2.5 5 5.5.8-4 3.9.9 5.5-4.9-2.6-4.9 2.6.9-5.5-4-3.9 5.5-.8Z",
    forget: "M12 4l2.5 5 5.5.8-4 3.9.9 5.5-4.9-2.6-4.9 2.6.9-5.5-4-3.9 5.5-.8Z M4 20 20 4",
    pin: "M4 11l8-7 8 7v9h-5v-5H9v5H4Z",
    unpin: "M4 11l8-7 8 7v9h-5v-5H9v5H4Z M3 21 21 3",
    sites: "M4 4h7v7H4Z M13 4h7v7h-7Z M4 13h7v7H4Z M13 13h7v7h-7Z",
    article: "M4 6h16 M4 10h16 M4 14h16 M4 18h9",
    zoom: "M10 4a6 6 0 1 0 0 12 6 6 0 0 0 0-12Z M14.5 14.5 20 20 M10 7.500v5 M7.5 10h5",
    pointer: "M6 3v15l4-3.5 2.5 6 3-1.3-2.5-6H18Z",
    ads: "M12 3l7 3v5c0 5-3 8-7 10-4-2-7-5-7-10V6Z",
    leave: "M6 6l12 12 M18 6 6 18",
  };

  // Keeps the focused line in the middle of a long list.
  const shown = 8;
  const from = $derived(Math.max(0, Math.min(session.focused - 3, (scene.options?.length ?? 0) - shown)));

  $effect(() => {
    session.scroll = (by) => text?.scrollBy({ top: by * text.clientHeight * 0.7, behavior: "smooth" });
  });
</script>

{#if bar.number > 0 && !["error", "keyboard", "article"].includes(scene.show)}
  <div class={["bar", { loading: bar.loading }]} role="status">
    {#if bar.video}
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d={bar.video.playing ? "M8 5v14 M16 5v14" : "M8 5l11 7-11 7Z"} /></svg>
      <span>{clock(bar.video.time)}{bar.video.length ? ` / ${clock(bar.video.length)}` : ""}</span>
    {:else if bar.note}
      <span><Phrase text={w.notes[bar.note] ?? ""} /></span>
    {:else}
      {#if !bar.secure && !bar.loading}<AlertIcon />{/if}
      <span>{bar.host}</span>
    {/if}
    {#if bar.loading}<i aria-label={w.loading}></i>{/if}
  </div>
{/if}

{#if scene.show === "menu" && scene.page}
  <div class="scrim"></div>
  <div class="door" role="menu" aria-label={scene.page.title}>
    <h2>{scene.page.title}</h2>
    <p class="host">{scene.page.host}</p>
    <ul>
      {#each session.items as item, i (item.action)}
        <li role="menuitem" class={{ focused: i === session.focused, off: item.off }} aria-current={i === session.focused}>
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d={icons[item.action]} /></svg>
          <span>{item.label}</span>
          {#if item.value}<b class={{ step: item.action === "zoom" }}>{item.value}</b>{/if}
        </li>
      {/each}
    </ul>
  </div>
{:else if scene.show === "list"}
  <div class="scrim"></div>
  <div class="door" role="listbox" aria-label={scene.label}>
    <h2>{scene.purpose === "sites" ? w.sites : scene.label || w.choice}</h2>
    <ul>
      {#each (scene.options ?? []).slice(from, from + shown) as option, i (from + i)}
        <li role="option" class={{ focused: from + i === session.focused }} aria-selected={from + i === session.focused}>
          <span>{option}</span>
          {#if scene.purpose === "select" && from + i === scene.selected}<svg class="tick" viewBox="0 0 24 24" aria-hidden="true"><path d="m5 12.5 4.5 4.500L19 7.5" /></svg>{/if}
        </li>
      {/each}
    </ul>
    <p class="count">{session.focused + 1} / {scene.options?.length ?? 0}</p>
  </div>
{:else if scene.show === "keyboard" && session.entry}
  <Keys
    entry={session.entry}
    title={scene.purpose === "address" ? w.address : scene.label || (scene.purpose === "search" ? w.search : w.field)}
    labels={{ ...session.t.keyboard.labels, ...(scene.purpose === "search" && { done: w.search }) }}
    secret={scene.kind === "password"} />
{:else if scene.show === "dialog"}
  <div class="scrim"></div>
  {#if session.entry}
    <Keys entry={session.entry} title={scene.label ?? ""} labels={session.t.keyboard.labels} />
  {:else}
    <div class="question" role="alertdialog" aria-label={scene.label}>
      <p class="host">{w.says(scene.page?.host ?? "")}</p>
      <p class="message">{scene.label}</p>
      {@render buttons()}
    </div>
  {/if}
{:else if scene.show === "error"}
  <main class="error">
    <h1>{session.failure.title}</h1>
    <p>{session.failure.text}</p>
    {@render buttons()}
  </main>
{:else if scene.show === "article" && scene.article}
  <main class="article" bind:this={text}>
    <article>
      <h1>{scene.article.title}</h1>
      {#each scene.article.blocks as block, i (i)}
        {#if block.kind === "title"}<h2>{block.text}</h2>{:else}<p class={{ point: block.kind === "point" }}>{block.text}</p>{/if}
      {/each}
    </article>
  </main>
{/if}

{#snippet buttons()}
  <div class="buttons">
    {#each session.buttons as button, i (button.order)}
      <span class={{ focused: i === session.focused }} aria-current={i === session.focused}>{button.label}</span>
    {/each}
  </div>
{/snippet}

<style>
  /* Only as large as its text: what is below goes on. */
  .bar {
    position: absolute;
    z-index: 5;
    bottom: calc(96 * var(--u));
    left: calc(48 * var(--u));
    display: flex;
    align-items: center;
    gap: calc(16 * var(--u));
    max-width: calc(1100 * var(--u));
    padding: calc(14 * var(--u)) calc(28 * var(--u));
    border-radius: calc(16 * var(--u));
    background: oklch(0.16 0.01 265 / 0.94);
    color: var(--ink);
    font-size: calc(30 * var(--u));
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
  }

  .bar span {
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .bar svg {
    flex: none;
    width: calc(34 * var(--u));
    height: calc(34 * var(--u));
  }

  .bar i {
    position: absolute;
    bottom: 0;
    left: 0;
    width: 40%;
    height: calc(5 * var(--u));
    background: var(--key);
    animation: pass 1.4s ease-in-out infinite;
  }

  @keyframes pass {
    from { transform: translateX(-100%); }
    to { transform: translateX(250%); }
  }

  .scrim {
    position: absolute;
    inset: 0;
    background: black;
    opacity: 0.6;
  }

  .door {
    position: absolute;
    inset: 0 0 0 auto;
    width: calc(900 * var(--u));
    padding: calc(48 * var(--u)) calc(64 * var(--u));
    box-sizing: border-box;
    background: var(--panel);
    animation: arrive 240ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  @keyframes arrive {
    from { transform: translateX(30%); opacity: 0; }
  }

  h1,
  h2,
  p {
    margin: 0;
  }

  .door h2 {
    margin: 0 calc(28 * var(--u));
    font-size: calc(46 * var(--u));
    font-weight: 700;
    letter-spacing: -0.02em;
    line-height: 1.2;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .host {
    margin: 0 calc(28 * var(--u));
    color: var(--ink-soft);
    font-size: calc(30 * var(--u));
  }

  ul {
    display: grid;
    gap: calc(2 * var(--u));
    margin: calc(24 * var(--u)) 0 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: flex;
    align-items: center;
    gap: calc(24 * var(--u));
    height: calc(68 * var(--u));
    padding: 0 calc(28 * var(--u));
    border-radius: calc(16 * var(--u));
    color: var(--ink-soft);
    font-size: calc(34 * var(--u));
    font-weight: 550;
  }

  [role="listbox"] li {
    height: calc(92 * var(--u));
  }

  li span {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  li b {
    flex: none;
    margin-left: auto;
    font-size: calc(30 * var(--u));
  }

  li.off {
    opacity: 0.55;
  }

  li.focused {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
    font-weight: 700;
  }

  .focused .step::before {
    content: "◂ ";
  }

  .focused .step::after {
    content: " ▸";
  }

  svg {
    flex: none;
    width: calc(40 * var(--u));
    height: calc(40 * var(--u));
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .tick {
    margin-left: auto;
  }

  .count {
    margin: calc(24 * var(--u)) calc(28 * var(--u));
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
  }

  .question {
    position: absolute;
    top: 50%;
    left: 50%;
    width: calc(1100 * var(--u));
    padding: calc(56 * var(--u)) calc(64 * var(--u));
    box-sizing: border-box;
    border-radius: calc(28 * var(--u));
    background: var(--panel);
    transform: translate(-50%, -50%);
  }

  .question .host {
    margin: 0 0 calc(20 * var(--u));
  }

  .message {
    max-height: calc(500 * var(--u));
    font-size: calc(38 * var(--u));
    line-height: 1.4;
    white-space: pre-line;
    overflow: hidden;
    overflow-wrap: anywhere;
  }

  .buttons {
    display: flex;
    gap: calc(24 * var(--u));
    margin-top: calc(56 * var(--u));
  }

  .buttons span {
    padding: calc(22 * var(--u)) calc(48 * var(--u));
    border-radius: calc(20 * var(--u));
    background: color-mix(in oklab, var(--ink) 10%, transparent);
    font-size: calc(38 * var(--u));
    font-weight: 650;
  }

  .buttons .focused {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
  }

  .error {
    position: absolute;
    inset: 0;
    display: flex;
    flex-direction: column;
    justify-content: center;
    padding: 0 calc(240 * var(--u));
    background: var(--ground);
  }

  .error h1 {
    font-size: calc(88 * var(--u));
    letter-spacing: -0.025em;
    line-height: 1.1;
  }

  .error p {
    max-width: calc(1200 * var(--u));
    margin-top: calc(32 * var(--u));
    color: var(--ink-soft);
    font-size: calc(40 * var(--u));
    line-height: 1.4;
  }

  .article {
    position: absolute;
    inset: 0;
    background: var(--ground);
    overflow-y: auto;
    scrollbar-width: none;
  }

  .article article {
    width: calc(1240 * var(--u));
    margin: 0 auto;
    padding: calc(96 * var(--u)) 0 calc(400 * var(--u));
    font-size: calc(40 * var(--u));
    line-height: 1.55;
    overflow-wrap: break-word;
  }

  .article h1 {
    margin-bottom: calc(56 * var(--u));
    font-size: calc(68 * var(--u));
    letter-spacing: -0.02em;
    line-height: 1.15;
  }

  .article h2 {
    margin: calc(56 * var(--u)) 0 calc(20 * var(--u));
    font-size: calc(48 * var(--u));
    line-height: 1.25;
  }

  .article p {
    margin-bottom: calc(32 * var(--u));
  }

  .article .point {
    padding-left: calc(40 * var(--u));
    border-left: calc(6 * var(--u)) solid var(--ink-soft);
  }
</style>
