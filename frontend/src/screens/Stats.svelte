<script lang="ts">
  import type { StatsView } from "./stats";
  import StatsChart from "./StatsChart.svelte";
  import Cap from "../input/Cap.svelte";
  import Phrase from "../input/Phrase.svelte";

  let { view, path, open }: { view: StatsView; /** In the settings. */ path: string; open: boolean } = $props();
</script>

<div class={["scrim", { open }]} data-key="Escape"></div>
<main class={["fits", { open }]} aria-hidden={!open}>
  <header>
    {#if path}<p class="path" data-key="Escape">{path} ›</p>{/if}
    <h1>{view.title}</h1>
    {#if view.message}<p class="message" role="status">{view.message}</p>{:else}<p>{view.subtitle}</p>{/if}
  </header>

  <ul class="tabs" role="tablist" data-hover>
    {#each view.tabs as tab, i (tab.id)}
      <li role="tab" class={{ selected: tab.selected, focused: tab.focused }} aria-selected={tab.selected} data-i={i}>{tab.label}</li>
    {/each}
  </ul>

  <section class={view.tab}>
    {#if view.waiting}
      <p class="waiting">{view.waiting}</p>
    {:else}
      {#each view.charts as chart (chart.id)}
        <StatsChart {chart} tick={view.tick} span={view.span} now={view.now} />
      {/each}

      {#if view.days}
        <figure class="days">
          <figcaption><span>{view.days.label}</span><span class="soft">{view.days.detail}</span><strong>{view.days.value}</strong></figcaption>
          <ol>
            {#each view.days.columns as day, i (i)}
              <li class={{ today: day.today }}>
                <span class="value">{day.value}</span>
                <i><span style:transform="scaleY({day.share})"></span></i>
                <span class="day">{day.label}</span>
              </li>
            {/each}
          </ol>
        </figure>
      {/if}

      {#if view.cores.length}
        <div class={["cores", { many: view.cores.length > 16 }]}>
          {#each view.cores as chart (chart.id)}
            <StatsChart {chart} tick={view.tick} span={view.span} now={view.now} bare />
          {/each}
        </div>
      {/if}

      {#each view.meters as meter (meter.label)}
        <div class="meter" style:--metric="var(--metric-{meter.metric})">
          <p><span>{meter.label}</span><strong>{meter.value}</strong></p>
          {#if meter.share !== null}<div><span style:transform="scaleX({meter.share})"></span></div>{/if}
        </div>
      {/each}

      {#if view.facts.length}
        <dl>
          {#each view.facts as fact (fact.label)}
            <div><dt>{fact.label}</dt><dd>{fact.value}</dd></div>
          {/each}
        </dl>
      {/if}

      {#if view.devices}
        <div class={["devices", view.tab]}>
          <div class="row head">
            {#each view.devices.columns as column, i (i)}<span>{column}</span>{/each}
          </div>
          <ul class="list">
            {#each view.devices.rows as row (row.id)}
              <li class={["row", { chosen: row.chosen, focused: row.focused }]} aria-current={row.chosen} data-i={row.index} data-row="1">
                {#each row.cells as cell, i (i)}<span>{cell}</span>{/each}
              </li>
            {/each}
          </ul>
          <p class="hint"><span><Phrase text={view.devices.hint} /></span><span>{view.devices.count}</span></p>
        </div>
      {/if}

      {#if view.own}<p class="own">{view.own}</p>{/if}

      {#if view.table}
        <div class="row head">
          {#each view.table.columns as column (column.id)}
            <span class={{ sorted: column.sorted }}>{column.label}{#if column.sorted}<svg viewBox="0 0 16 10" aria-hidden="true"><path d={column.id === "name" ? "M0 10 8 0l8 10Z" : "M0 0h16L8 10Z"} /></svg>{/if}</span>
          {/each}
        </div>
        <ul class="list">
          {#each view.table.rows as row (row.id)}
            <li class={["row", { focused: row.focused }]} aria-current={row.focused} data-i={row.index} data-row="1">
              <span>{row.name}</span><span>{row.cpu}</span><span>{row.memory}</span><span>{row.gpu}</span>
            </li>
          {/each}
        </ul>
        <p class="hint"><span><Phrase text={view.table.hint} /></span><span>{view.table.count}</span></p>
        {#if view.table.detail}
          <div class="detail">
            <p class="path">{view.table.detail.path || view.table.detail.name}</p>
            <p>{view.table.detail.facts}</p>
            {#if view.table.detail.refused}<p class="refused">{view.table.detail.refused}</p>{/if}
            {#if view.table.detail.action}<p class="action"><kbd><Cap name="OK" /></kbd>{view.table.detail.action}</p>{/if}
          </div>
        {/if}
      {/if}
    {/if}
  </section>

  {#if view.dialog}
    <div class="ask" role="alertdialog" aria-label={view.dialog.title}>
      <div>
        <h2>{view.dialog.title}</h2>
        <p>{view.dialog.text}</p>
        <ul data-hover>
          {#each view.dialog.answers as answer, i (answer.label)}
            <li class={{ focused: answer.focused }} aria-current={answer.focused} data-i={i} data-row="2">{answer.label}</li>
          {/each}
        </ul>
      </div>
    </div>
  {/if}
</main>

<style>
  .scrim,
  main {
    position: absolute;
    z-index: 120;
    --move: 220ms cubic-bezier(0.16, 1, 0.3, 1);
  }

  .scrim {
    inset: 0;
    background: black;
    opacity: 0;
    pointer-events: none;
    transition: opacity var(--move);
  }

  .scrim.open {
    opacity: 0.6;
    pointer-events: auto;
  }

  main {
    inset: calc(40 * var(--u)) calc(60 * var(--u));
    display: grid;
    grid-template: auto minmax(0, 1fr) / calc(310 * var(--u)) minmax(0, 1fr);
    gap: calc(22 * var(--u)) calc(32 * var(--u));
    padding: calc(34 * var(--u)) calc(40 * var(--u));
    border-radius: calc(48 * var(--u));
    background: var(--panel);
    backdrop-filter: var(--panel-filter);
    box-shadow: 0 0 0 calc(3 * var(--u)) oklch(1 0 0 / 0.16), 0 calc(20 * var(--u)) calc(80 * var(--u)) oklch(0 0 0 / 0.7);
    color: var(--ink);
    overflow: hidden;
    opacity: 0;
    transform: scale(0.94);
    visibility: hidden;
    transition:
      transform var(--move),
      opacity var(--move),
      visibility 0s 220ms;
  }

  main.open {
    opacity: 1;
    transform: none;
    visibility: visible;
    transition:
      transform var(--move),
      opacity var(--move);
  }

  h1,
  h2,
  p,
  ul,
  ol,
  dl,
  dd {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  header {
    grid-column: 1 / -1;
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: calc(40 * var(--u));
  }

  h1 {
    font-family: var(--display);
    font-size: calc(52 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    text-transform: var(--display-case);
    line-height: 1.1;
    white-space: nowrap;
  }

  /* On one line, for the panel to keep its height. */
  header .path {
    flex: none;
    margin-right: calc(-24 * var(--u));
  }

  .path + h1 {
    margin-right: auto;
  }

  header p {
    overflow: hidden;
    color: var(--ink-soft);
    font-size: calc(30 * var(--u));
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  header .message {
    color: var(--ink);
    font-weight: 700;
  }

  .tabs {
    display: grid;
    align-content: start;
    gap: calc(10 * var(--u));
  }

  .tabs li {
    padding: calc(20 * var(--u)) calc(26 * var(--u));
    border-radius: calc(20 * var(--u));
    color: var(--ink-soft);
    font-size: calc(34 * var(--u));
    font-weight: 500;
    white-space: nowrap;
  }

  .tabs .selected {
    background: color-mix(in oklab, var(--ink) 12%, transparent);
    color: var(--ink);
    font-weight: 700;
  }

  .focused {
    box-shadow: var(--focus-shadow);
  }

  .tabs .focused {
    background: var(--key);
    color: var(--key-ink);
    transform: scale(var(--row-scale));
  }

  section {
    display: flex;
    flex-direction: column;
    gap: calc(18 * var(--u));
    min-height: 0;
  }

  section > :global(figure) {
    flex: 1;
  }

  section.overview {
    display: grid;
    grid-template: minmax(0, 1fr) minmax(0, 1fr) auto / minmax(0, 1fr) minmax(0, 1fr);
  }

  .waiting {
    margin: auto;
    grid-area: 1 / 1 / -1 / -1;
    color: var(--ink-soft);
    font-size: calc(34 * var(--u));
  }

  .own {
    grid-column: 1 / -1;
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
  }

  .days {
    display: flex;
    flex-direction: column;
    gap: calc(12 * var(--u));
    min-height: 0;
    margin: 0;
    padding: calc(18 * var(--u)) calc(24 * var(--u));
    border-radius: calc(24 * var(--u));
    background: color-mix(in oklab, var(--ink) 5.5%, transparent);
  }

  .days figcaption {
    display: flex;
    align-items: baseline;
    gap: calc(16 * var(--u));
    font-size: calc(32 * var(--u));
    font-weight: 600;
    white-space: nowrap;
  }

  .days figcaption > :first-child {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .days .soft {
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    font-weight: 500;
  }

  .days strong {
    font-size: calc(44 * var(--u));
    font-weight: 700;
    line-height: 1;
  }

  .days ol {
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    flex: 1;
    gap: calc(20 * var(--u));
    min-height: 0;
  }

  .days li {
    display: flex;
    flex-direction: column;
    gap: calc(6 * var(--u));
    min-height: 0;
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
    line-height: 1.2;
    text-align: center;
    white-space: nowrap;
  }

  .days li.today {
    color: var(--ink);
    font-weight: 700;
  }

  .days .value {
    min-height: 1.2em;
  }

  .days i {
    flex: 1;
    min-height: 0;
    border-bottom: calc(3 * var(--u)) solid color-mix(in oklab, var(--ink) 28%, transparent);
  }

  .days i span {
    display: block;
    height: 100%;
    border-radius: calc(8 * var(--u)) calc(8 * var(--u)) 0 0;
    background: var(--metric-cpu);
    opacity: 0.6;
    transform-origin: bottom;
  }

  .days .today i span {
    opacity: 1;
  }

  .cores {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    grid-auto-rows: minmax(0, 1fr);
    gap: calc(12 * var(--u));
    flex: 1.7;
    min-height: 0;
  }

  .cores.many {
    grid-template-columns: repeat(8, minmax(0, 1fr));
  }

  .meter {
    padding: calc(20 * var(--u)) calc(24 * var(--u));
    border-radius: calc(24 * var(--u));
    background: color-mix(in oklab, var(--ink) 5.5%, transparent);
  }

  .meter p {
    display: flex;
    justify-content: space-between;
    font-size: calc(32 * var(--u));
  }

  .meter strong {
    font-weight: 700;
  }

  .meter div {
    height: calc(20 * var(--u));
    margin-top: calc(14 * var(--u));
    border-radius: calc(10 * var(--u));
    background: color-mix(in oklab, var(--ink) 14%, transparent);
    overflow: hidden;
  }

  .meter div span {
    display: block;
    height: 100%;
    background: var(--metric);
    transform-origin: left;
  }

  dl {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0 calc(48 * var(--u));
  }

  dl div {
    display: flex;
    justify-content: space-between;
    gap: calc(24 * var(--u));
    padding: calc(11 * var(--u)) 0;
    border-bottom: calc(2 * var(--u)) solid oklch(1 0 0 / 0.12);
    font-size: calc(30 * var(--u));
  }

  dt {
    color: var(--ink-soft);
    white-space: nowrap;
  }

  dd {
    overflow: hidden;
    font-weight: 600;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .row {
    display: grid;
    grid-template-columns: minmax(0, 1fr) repeat(3, calc(240 * var(--u)));
    align-items: center;
    gap: calc(20 * var(--u));
    padding: 0 calc(26 * var(--u));
  }

  .row span {
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .row span + span {
    text-align: right;
  }

  .head {
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
  }

  .head .sorted {
    color: var(--ink);
    font-weight: 700;
    text-decoration: underline;
    text-underline-offset: 0.35em;
  }

  .head svg {
    width: calc(18 * var(--u));
    height: calc(12 * var(--u));
    margin-left: calc(10 * var(--u));
    fill: currentColor;
  }

  .list {
    display: grid;
    align-content: start;
    grid-auto-rows: calc(58 * var(--u));
    height: calc(522 * var(--u));
    margin-top: calc(-8 * var(--u));
  }

  .list li {
    border-radius: calc(16 * var(--u));
    font-size: calc(32 * var(--u));
  }

  .list li:nth-child(odd) {
    background: color-mix(in oklab, var(--ink) 4.5%, transparent);
  }

  .list li.focused {
    background: var(--key);
    color: var(--key-ink);
    font-weight: 700;
  }

  .devices {
    display: grid;
    gap: calc(8 * var(--u));
  }

  .devices .row {
    grid-template-columns: minmax(0, 1fr) calc(110 * var(--u)) repeat(2, calc(120 * var(--u))) repeat(2, calc(150 * var(--u)));
    gap: calc(14 * var(--u));
  }

  .devices.network .row {
    grid-template-columns: minmax(0, 1fr) calc(140 * var(--u)) calc(190 * var(--u)) repeat(3, calc(190 * var(--u)));
  }

  .devices.screen .row {
    grid-template-columns: minmax(0, 1fr) repeat(3, calc(220 * var(--u)));
  }

  /* Four rows, whatever there is: the graph does not move when one goes. */
  .devices .list {
    height: calc(232 * var(--u));
    margin-top: 0;
  }

  .devices.screen .list {
    height: calc(290 * var(--u));
  }

  .devices li {
    font-size: calc(30 * var(--u));
  }

  /* The one of the graph: a bar, not a colour alone. */
  .devices li.chosen {
    box-shadow: inset calc(8 * var(--u)) 0 0 var(--ink);
    font-weight: 700;
  }

  .devices li.chosen.focused {
    box-shadow: var(--focus-shadow);
  }

  .hint {
    display: flex;
    justify-content: space-between;
    padding: 0 calc(26 * var(--u));
    color: var(--ink-soft);
    font-size: calc(28 * var(--u));
  }

  .detail {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-content: center;
    align-items: center;
    flex: 1;
    gap: calc(8 * var(--u)) calc(32 * var(--u));
    padding: 0 calc(26 * var(--u));
    border-radius: calc(24 * var(--u));
    background: color-mix(in oklab, var(--ink) 8%, transparent);
    font-size: calc(28 * var(--u));
  }

  .detail p {
    grid-column: 1;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .detail .path {
    color: var(--ink-soft);
  }

  .detail .refused {
    color: var(--alert);
  }

  .detail .action {
    grid-area: 1 / 2 / span 2;
    display: flex;
    align-items: center;
    gap: calc(16 * var(--u));
    font-weight: 600;
  }

  /* The path keeps the whole line when there is nothing to do. */
  .detail:not(:has(.action)) p {
    grid-column: 1 / -1;
  }

  kbd {
    padding: calc(8 * var(--u)) calc(20 * var(--u));
    border-radius: var(--round-pill);
    background: var(--key);
    color: var(--key-ink);
    font: inherit;
    line-height: 1.2;
  }

  .ask {
    position: absolute;
    inset: 0;
    display: grid;
    place-items: center;
    background: oklch(0 0 0 / 0.65);
  }

  .ask > div {
    width: calc(900 * var(--u));
    padding: calc(56 * var(--u));
    border-radius: calc(40 * var(--u));
    background: var(--ground);
    box-shadow: 0 0 0 calc(3 * var(--u)) oklch(1 0 0 / 0.2);
    text-align: center;
  }

  h2 {
    font-size: calc(52 * var(--u));
    line-height: 1.2;
    overflow-wrap: anywhere;
  }

  .ask p {
    margin: calc(16 * var(--u)) 0 calc(44 * var(--u));
    color: var(--ink-soft);
    font-size: calc(34 * var(--u));
  }

  .ask ul {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: calc(24 * var(--u));
  }

  .ask li {
    padding: calc(28 * var(--u)) 0;
    border-radius: var(--round-pill);
    background: color-mix(in oklab, var(--ink) 10%, transparent);
    font-size: calc(40 * var(--u));
    font-weight: 600;
  }

  .ask li.focused {
    background: var(--key);
    color: var(--key-ink);
  }
</style>
