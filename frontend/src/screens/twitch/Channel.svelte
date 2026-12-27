<script lang="ts">
  import AlertIcon from "../../AlertIcon.svelte";
  import Row from "./Row.svelte";
  import type { ChannelView } from "./view";

  let { channel }: { channel: ChannelView } = $props();

  let broken = $state("");
</script>

<!-- The rows take the place of the rest when they have the focus. -->
<div class={["channel", { rows: channel.focused < 0 }]}>
  <div class="about">
    <div class="avatar">
      <span>{channel.name.slice(0, 1)}</span>
      {#if channel.avatar && channel.avatar !== broken}
        <img src={channel.avatar} alt="" decoding="async" onerror={() => (broken = channel.avatar)} />
      {/if}
    </div>
    <div class="words">
      <p class={["state", { live: channel.live }]}>{channel.state}</p>
      <h2>{channel.title}</h2>
      <p class="facts">
        {#if channel.game}<strong>{channel.game}</strong>{/if}
        {#if channel.followed}<span>{channel.followed}</span>{/if}
        {#if channel.warning}<span class="warning"><AlertIcon />{channel.warning}</span>{/if}
      </p>
      <p class="description">{channel.description}</p>
    </div>
  </div>
  <ul>
    {#each channel.actions as { id, label }, i (id)}
      <li class={{ focused: i === channel.focused }} aria-current={i === channel.focused} data-row="0" data-i={i}>{label}</li>
    {/each}
  </ul>
  {#each channel.rows as row, i (row.id)}
    <Row {row} top={556 + i * 452} />
  {/each}
</div>

<style>
  .channel {
    position: absolute;
    inset: 0;
    transition: transform var(--move);
  }

  .channel.rows {
    transform: translateY(calc(-534 * var(--u)));
  }

  /* Under the header, which does not move. */
  .about,
  ul {
    transition: opacity var(--move);
  }

  .rows .about,
  .rows ul {
    opacity: 0;
  }

  .about {
    position: absolute;
    inset: calc(34 * var(--u)) calc(96 * var(--u)) auto;
    display: flex;
    gap: calc(56 * var(--u));
  }

  .avatar {
    position: relative;
    flex: none;
    display: grid;
    place-items: center;
    width: calc(260 * var(--u));
    height: calc(260 * var(--u));
    border-radius: 50%;
    background: oklch(var(--lit-l) calc(var(--lit-c) * 0.6) var(--hue));
    font-size: calc(110 * var(--u));
    font-weight: 700;
  }

  .avatar span {
    opacity: 0.4;
  }

  img {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    border-radius: inherit;
    object-fit: cover;
  }

  .words {
    min-width: 0;
    flex: 1;
  }

  h2,
  p {
    margin: 0;
  }

  .state {
    display: flex;
    align-items: center;
    gap: calc(16 * var(--u));
    color: var(--ink-soft);
    font-size: calc(34 * var(--u));
    font-weight: 600;
    line-height: 1.3;
  }

  .live {
    color: var(--ink);
  }

  .live::before {
    width: calc(18 * var(--u));
    height: calc(18 * var(--u));
    border-radius: 50%;
    background: oklch(0.65 0.23 25);
    content: "";
  }

  h2,
  .description {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    max-width: calc(1360 * var(--u));
    overflow: hidden;
    overflow-wrap: anywhere;
  }

  h2 {
    margin-top: calc(12 * var(--u));
    font-size: calc(52 * var(--u));
    font-weight: 700;
    letter-spacing: -0.02em;
    line-height: 1.15;
  }

  .facts {
    display: flex;
    gap: calc(36 * var(--u));
    margin-top: calc(18 * var(--u));
    color: var(--ink-soft);
    font-size: calc(32 * var(--u));
    line-height: 1.3;
    white-space: nowrap;
  }

  .facts strong {
    min-width: 0;
    color: var(--ink);
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .facts span {
    flex: none;
  }

  .warning {
    display: flex;
    align-items: center;
    gap: calc(14 * var(--u));
    color: var(--alert);
  }

  .description {
    margin-top: calc(18 * var(--u));
    color: var(--ink-soft);
    font-size: calc(30 * var(--u));
    line-height: 1.35;
  }

  /* Fixed, for the actions to stay when the rest arrives. */
  ul {
    position: absolute;
    inset: calc(428 * var(--u)) calc(96 * var(--u)) auto;
    display: flex;
    gap: calc(28 * var(--u));
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    height: calc(84 * var(--u));
    padding: 0 calc(40 * var(--u));
    border-radius: var(--round-row);
    background: color-mix(in oklab, var(--ink) 9%, transparent);
    color: var(--ink-soft);
    font-size: calc(36 * var(--u));
    font-weight: 600;
    line-height: calc(84 * var(--u));
    white-space: nowrap;
  }

  li.focused {
    background: var(--key);
    color: var(--key-ink);
    box-shadow: var(--focus-shadow);
    font-weight: 700;
    transform: scale(1.05);
  }
</style>
