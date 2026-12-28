<script lang="ts">
  import { pageHeight, pageWidth } from "./scale.svelte";
  import ActionHint from "./ActionHint.svelte";
  import AlertIcon from "./AlertIcon.svelte";
  import AppIcon from "./AppIcon.svelte";
  import { placeRows, type DiscoverView } from "./screens/discover";
  import StatusBar from "./StatusBar.svelte";
  import Tile from "./Tile.svelte";
  import type { HomeView } from "./types";
  import Cap from "./input/Cap.svelte";
  import Phrase from "./input/Phrase.svelte";
  import { onLinux } from "./system";

  let { view, home }: { view: DiscoverView; home: HomeView } = $props();

  // In pixels of the 1080p page.
  const step = 428;
  const fit = $derived(Math.floor((pageWidth() - 160) / step));
  /** Drawn before and after what is shown: it takes time to slide. */
  const spare = 2;
  /** Under the clock, or under an application in a corner. */
  const anchor = $derived(home.aside ? 446 : 178);

  const focusedRow = $derived(Math.max(0, view.row));
  const tops = $derived(placeRows(view.rows, focusedRow, anchor, Boolean(view.message)));
  const hero = $derived(view.rows[0]?.shape === "hero" ? view.rows[0] : undefined);
  /** The large picture, or the message in its place, is in sight. */
  const top = $derived(focusedRow === 0 && Boolean(hero || view.message));
  const leading = $derived(hero?.choices[hero.focused]);

  const lines = $derived(
    view.rows.map((row, i) => {
      // The edge of one more picture tells that there are others.
      const shift = Math.max(0, Math.min(row.focused - 1, row.choices.length - fit));
      const from = Math.max(0, shift - spare);
      const all = row.choices.map((choice, index) => ({ choice, index }));
      return { row, i, shift, top: tops[i]!, shown: row.shape === "wide" ? all.slice(from, shift + fit + 1 + spare) : all };
    }),
  );
  /** A page too long for the screen: what is far from it is not drawn. */
  const near = (at: number) => at > -500 && at < pageHeight() + 420;

  let broken = $state("");
</script>

<main class={[home.aside, { over: home.over, top }]}>
  {#if hero && leading}
    <section class="hero" style:--hue={leading.hue} aria-hidden={!top}>
      {#if leading.tile.image && leading.tile.image !== broken && !home.over && !home.aside}
        {#key leading.id}
          <div class="scene">
            <img src={leading.tile.image} alt="" decoding="async" onerror={() => (broken = leading.tile.image)} />
          </div>
        {/key}
      {/if}
      <div class="words" aria-current={view.row === 0} data-row="0" data-i={hero.focused}>
        {#if leading.kicker}<p class="kicker">{leading.kicker}</p>{/if}
        <h1 class={{ linux: onLinux() }}>{leading.tile.name}</h1>
        {#if leading.tile.title}<p class="title">{leading.tile.title}</p>{/if}
        {#if leading.tile.details}<p class="details">{leading.tile.details}</p>{/if}
        {#if leading.tile.progress > 0}<div class="watched"><i style:--done={leading.tile.progress}></i></div>{/if}
        <div class={["hints", { resting: view.row !== 0 }]}>
          <ActionHint action={{ button: view.ok, label: leading.ok }} />
          {#if view.row === 0 && leading.hold}<small><Phrase text={leading.hold} /></small>{/if}
        </div>
      </div>
      {#if hero.choices.length > 1}
        <ol>
          {#each hero.choices as choice, i (choice.id)}<li class={{ lit: i === hero.focused }}></li>{/each}
        </ol>
      {/if}
    </section>
  {:else if view.message}
    <section class="hero" style:--hue={250}>
      <div class="words">
        <h1>{view.message.title}</h1>
        {#if view.message.text}<p class="details wrap">{view.message.text}</p>{/if}
        {#if view.message.busy}<div class="progress"><span></span></div>{/if}
      </div>
    </section>
  {/if}

  {#each lines as { row, i, shift, top: at, shown } (row.id)}
    {#if row.shape !== "hero" && near(at)}
      {const active = $derived(i === view.row)}
      <section class={["row", row.shape, { gone: focusedRow > 0 && at < anchor - 1 }]} style:--top={at}>
        <header>
          <h2>{row.title}</h2>
          {#if active}
            <p>{#each view.hints as { button, label } (label)}<span>{#if button}<kbd><Cap name={button} /></kbd>{/if}<Phrase text={label} /></span>{/each}</p>
          {/if}
        </header>
        <ul style:--shift={shift * step}>
          {#each shown as { choice, index } (choice.id)}
            {const focused = $derived(active && index === row.focused)}
            <li class={{ focused }} aria-current={focused} data-row={i} data-i={index} style:--left={index * step} style:--hue={choice.hue}>
              {#if row.shape === "wide"}
                <Tile tile={choice.tile} {focused} />
              {:else if row.shape === "lines"}
                {#if choice.mark}<svg class={{ alert: choice.mark.alert }} viewBox="0 0 24 24" aria-hidden="true"><path d={choice.mark.sign} /></svg>{/if}
                <div class="line">
                  <strong>{choice.tile.name}</strong>
                  <em>{choice.tile.details}</em>
                </div>
                {#if choice.mark}
                  <div class="mark">
                    {choice.mark.value}
                    {#if choice.mark.progress !== undefined}<div><i style:--done={choice.mark.progress}></i></div>{/if}
                  </div>
                {/if}
              {:else}
                <b><AppIcon icon={choice.id} name={choice.tile.name} /></b>
                {choice.tile.name}
              {/if}
            </li>
          {/each}
        </ul>
      </section>
    {/if}
  {/each}

  {#if view.note}<p class="note" role="status"><AlertIcon />{view.note}</p>{/if}
  <StatusBar view={home} />
</main>

<style>
  main {
    position: absolute;
    inset: 0;
    isolation: isolate;
    overflow: hidden;
    background: var(--page) var(--ground);
    --move: 240ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  /* Something plays behind. At the top of the page it takes the place of the
     large picture; further down, the rows need a ground. */
  .over {
    background: none;
  }

  .over::before,
  .over::after {
    position: absolute;
    inset: 0;
    z-index: -1;
    content: "";
    transition: opacity var(--move);
  }

  .over::before {
    --dense: color-mix(in oklch, var(--ground) 95%, transparent);
    --thin: color-mix(in oklch, var(--ground) 46%, transparent);
    background: linear-gradient(color-mix(in oklch, var(--ground) 80%, transparent) 9%, var(--thin) 22%, var(--thin) 26%, var(--dense) 52%);
  }

  .over::after {
    background: color-mix(in oklch, var(--ground) 93%, transparent);
  }

  .over.top::after,
  .over:not(.top)::before {
    opacity: 0;
  }

  .hero {
    position: absolute;
    inset: 0 0 auto;
    height: calc(690 * var(--u));
    transition:
      transform var(--move),
      opacity var(--move);
  }

  main:not(.top) .hero {
    opacity: 0;
    transform: translateY(calc(-160 * var(--u)));
    pointer-events: none;
  }

  /* The picture melts into the page towards the words, the first row and the clock. */
  .scene {
    position: absolute;
    inset: 0 0 auto auto;
    width: calc(1290 * var(--u));
    height: calc(726 * var(--u));
    mask-image:
      linear-gradient(90deg, transparent, rgb(0 0 0 / 0.3) 26%, #000 62%),
      linear-gradient(0deg, transparent, rgb(0 0 0 / 0.4) 20%, #000 46%),
      linear-gradient(180deg, rgb(0 0 0 / 0.12) 14%, #000 40%);
    mask-composite: intersect;
    animation: appear 240ms ease-out;
  }

  .scene img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }

  @keyframes appear {
    from {
      opacity: 0;
    }
  }

  .words {
    position: absolute;
    left: calc(96 * var(--u));
    bottom: calc(52 * var(--u));
    display: grid;
    justify-items: start;
    width: calc(1040 * var(--u));
  }

  /* Next to the application in the corner. */
  .left .words {
    left: calc(784 * var(--u));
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

  .kicker {
    margin-bottom: calc(14 * var(--u));
    color: var(--ink-soft);
    font-size: calc(32 * var(--u));
    font-weight: 600;
    line-height: 1.2;
  }

  h1 {
    display: -webkit-box;
    padding-bottom: 0.1em; /* or the cut would clip descenders */
    overflow: hidden;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    font-family: var(--display);
    font-size: calc(84 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    line-height: 1.04;
    overflow-wrap: anywhere;
    text-transform: var(--display-case);
    text-wrap: balance;
  }

  /* WebKit draws the accents of the line that is cut in this room: less of it. */
  h1.linux {
    margin-bottom: 0.05em;
    padding-bottom: 0.05em;
  }

  .title,
  .details {
    max-width: 100%;
    margin-top: calc(10 * var(--u));
    overflow: hidden;
    font-size: calc(36 * var(--u));
    font-weight: 500;
    line-height: 1.3;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .wrap {
    white-space: normal;
  }

  .title ~ .details {
    margin-top: 0;
    color: var(--ink-soft);
  }

  .watched {
    width: calc(420 * var(--u));
    height: calc(8 * var(--u));
    margin-top: calc(20 * var(--u));
    border-radius: calc(4 * var(--u));
    background: color-mix(in oklab, var(--ink) 25%, transparent);
    overflow: hidden;
  }

  .watched i {
    display: block;
    height: 100%;
    background: var(--ink);
    transform: scaleX(var(--done));
    transform-origin: left;
  }

  .hints {
    display: flex;
    align-items: center;
    gap: calc(48 * var(--u));
    margin-top: calc(30 * var(--u));
  }

  /* A real button, or nothing would show that the focus is here. */
  .hints:not(.resting) :global(.hint) {
    padding: calc(14 * var(--u)) calc(38 * var(--u)) calc(14 * var(--u)) calc(16 * var(--u));
    border-radius: var(--round-pill);
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
  }

  .hints:not(.resting) :global(kbd) {
    background: var(--key-ink);
    color: var(--key);
  }

  /* The key acts elsewhere for now. */
  .resting {
    opacity: 0.45;
  }

  small {
    color: var(--ink-soft);
    font-size: calc(30 * var(--u));
    font-weight: 500;
  }

  ol {
    position: absolute;
    right: calc(96 * var(--u));
    bottom: calc(70 * var(--u));
    display: flex;
    gap: calc(14 * var(--u));
  }

  ol li {
    width: calc(16 * var(--u));
    height: calc(16 * var(--u));
    border-radius: calc(8 * var(--u));
    background: color-mix(in oklab, var(--ink) 40%, transparent);
  }

  ol .lit {
    width: calc(52 * var(--u));
    background: var(--ink);
  }

  .row {
    position: absolute;
    inset: 0 0 auto;
    transform: translateY(calc(var(--top) * var(--u)));
    transition:
      transform var(--move),
      opacity var(--move);
  }

  .gone {
    opacity: 0;
    pointer-events: none;
  }

  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    height: calc(48 * var(--u));
    margin: 0 calc(96 * var(--u));
    color: var(--ink-soft);
    white-space: nowrap;
  }

  h2 {
    color: var(--ink);
    font-size: calc(36 * var(--u));
    font-weight: 650;
    line-height: 1.2;
  }

  header p {
    display: flex;
    gap: calc(36 * var(--u));
    font-size: calc(28 * var(--u));
    font-weight: 500;
  }

  kbd {
    margin-right: calc(14 * var(--u));
    padding: calc(5 * var(--u)) calc(16 * var(--u));
    border-radius: var(--round-pill);
    background: var(--key);
    color: var(--key-ink);
    font: inherit;
    font-weight: 750;
  }

  .row ul {
    margin-top: calc(24 * var(--u));
  }

  .wide ul {
    transform: translateX(calc(var(--shift) * -1 * var(--u)));
    transition: transform var(--move);
  }

  /* Each at its place: those out of sight are not there. */
  .wide li {
    position: absolute;
    left: calc((96 + var(--left)) * var(--u));
    width: calc(380 * var(--u));
  }

  .lines ul {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: calc(12 * var(--u)) calc(24 * var(--u));
    margin-inline: calc(68 * var(--u));
  }

  .lines li {
    display: flex;
    align-items: center;
    gap: calc(24 * var(--u));
    height: calc(100 * var(--u));
    padding: 0 calc(28 * var(--u));
    border-radius: var(--round-row);
  }

  .line {
    flex: 1;
    display: grid;
    min-width: 0;
  }

  .lines svg {
    flex: none;
    width: calc(40 * var(--u));
    height: calc(40 * var(--u));
    fill: none;
    stroke: currentColor;
    stroke-width: 2.4;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .lines li:not(.focused) svg {
    color: var(--ink-soft);
  }

  .lines li:not(.focused) .alert {
    color: var(--alert);
  }

  .mark {
    flex: none;
    min-width: calc(130 * var(--u));
    font-size: calc(34 * var(--u));
    font-weight: 700;
    line-height: 1.2;
    text-align: right;
    white-space: nowrap;
  }

  .mark div {
    height: calc(8 * var(--u));
    margin-top: calc(8 * var(--u));
    border-radius: calc(4 * var(--u));
    background: color-mix(in oklab, currentColor 24%, transparent);
    overflow: hidden;
  }

  .mark i {
    display: block;
    height: 100%;
    background: currentColor;
    transform: scaleX(var(--done));
    transform-origin: left;
  }

  strong,
  em {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  strong {
    font-size: calc(32 * var(--u));
    font-weight: 600;
    line-height: 1.3;
  }

  em {
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    font-style: normal;
    line-height: 1.3;
  }

  .links ul {
    display: flex;
    gap: calc(24 * var(--u));
    margin-inline: calc(96 * var(--u));
  }

  .links li {
    display: flex;
    align-items: center;
    gap: calc(22 * var(--u));
    height: calc(96 * var(--u));
    padding: 0 calc(34 * var(--u));
    border-radius: var(--round-row);
    background: color-mix(in oklab, var(--ink) 9%, transparent);
    color: var(--ink-soft);
    font-size: calc(32 * var(--u));
    font-weight: 600;
    white-space: nowrap;
  }

  .links b {
    width: calc(40 * var(--u));
    height: calc(40 * var(--u));
  }

  :is(.lines, .links) li.focused {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
  }

  .focused em {
    color: inherit;
  }

  .note {
    position: absolute;
    z-index: 100;
    top: calc(152 * var(--u));
    left: 50%;
    display: flex;
    align-items: center;
    gap: calc(14 * var(--u));
    padding: calc(8 * var(--u)) calc(24 * var(--u));
    border-radius: var(--round-pill);
    background: var(--ground);
    color: var(--alert);
    font-size: calc(28 * var(--u));
    font-weight: 500;
    line-height: 1.2;
    white-space: nowrap;
    transform: translateX(-50%);
  }

  .progress {
    width: calc(420 * var(--u));
    height: calc(6 * var(--u));
    margin-top: calc(36 * var(--u));
    border-radius: calc(3 * var(--u));
    background: color-mix(in oklab, var(--ink) 18%, transparent);
    overflow: hidden;
  }

  .progress span {
    display: block;
    width: 35%;
    height: 100%;
    border-radius: inherit;
    background: var(--ink);
    animation: slide 1.4s ease-in-out infinite;
  }

  :global([data-motion="reduced"]) .progress {
    display: none;
  }

  @keyframes slide {
    from {
      transform: translateX(-100%);
    }
    to {
      transform: translateX(290%);
    }
  }
</style>
