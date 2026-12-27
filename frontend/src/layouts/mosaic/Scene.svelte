<script lang="ts">
  import ActionHint from "../../ActionHint.svelte";
  import AppIcon from "../../AppIcon.svelte";
  import type { Choice } from "../../screens/discover";

  /** A choice of Discover whose words are over its picture. It fills its parent. */
  let { choice, ok, focused, large = false, tall = false }: { choice: Choice; ok: string; focused: boolean; large?: boolean; tall?: boolean } = $props();

  let broken = $state<string[]>([]);
  const { tile } = $derived(choice);
  /** The one that has the shape, or else the other. */
  const image = $derived((tall ? [tile.poster, tile.image] : [tile.image, tile.poster]).find((one) => one && !broken.includes(one)) ?? "");
</script>

<div class={["scene", { large, focused, plain: !image }]}>
  {#if image}<img src={image} alt="" loading="lazy" decoding="async" onerror={() => broken.push(image)} />{/if}
  {#if choice.kicker}
    <p class="kicker"><span><AppIcon icon={choice.screen} name={choice.kicker} /></span><b>{choice.kicker}</b></p>
  {/if}
  <div class="words">
    <h2>{tile.name}</h2>
    {#if large && tile.title}<p>{tile.title}</p>{/if}
    {#if tile.details || choice.mark?.value}<p>{choice.mark?.value && !tile.details.includes(choice.mark.value) ? [tile.details, choice.mark.value].filter(Boolean).join(" · ") : tile.details}</p>{/if}
    {#if tile.progress || choice.mark?.progress}<div class="watched"><i style:--done={tile.progress || choice.mark?.progress}></i></div>{/if}
    {#if large}<div class="hints"><ActionHint action={{ button: ok, label: choice.ok }} /></div>{/if}
  </div>
</div>

<style>
  /* Over a picture, the words are light in every theme. */
  .scene {
    position: absolute;
    inset: 0;
    color: oklch(0.96 0.01 90);
    --shade: 0.11 0.02 var(--hue);
  }

  .plain {
    color: var(--ink-soft);
  }

  .plain.focused {
    background: oklch(var(--lit-l) var(--lit-c) var(--hue));
    color: var(--ink);
  }

  img {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    object-fit: cover;
  }

  .scene:not(.plain)::after {
    position: absolute;
    inset: 0;
    background: linear-gradient(transparent 22%, oklch(var(--shade) / 0.62) 58%, oklch(var(--shade) / 0.94) 90%);
    content: "";
  }

  .kicker,
  .words {
    position: absolute;
    z-index: 1;
  }

  .kicker {
    top: calc(18 * var(--u));
    left: calc(18 * var(--u));
    display: flex;
    align-items: center;
    gap: calc(12 * var(--u));
    box-sizing: border-box;
    max-width: calc(100% - 36 * var(--u));
    padding: calc(6 * var(--u)) calc(18 * var(--u)) calc(6 * var(--u)) calc(14 * var(--u));
    border-radius: var(--round-pill);
    font-weight: 650;
  }

  .scene:not(.plain) .kicker {
    background: oklch(var(--shade) / 0.78);
  }

  .kicker span {
    flex: none;
    width: calc(28 * var(--u));
    height: calc(28 * var(--u));
  }

  b {
    overflow: hidden;
    font-weight: inherit;
    text-overflow: ellipsis;
  }

  .words {
    inset: auto calc(26 * var(--u)) calc(20 * var(--u));
  }

  .large .words {
    inset: auto calc(40 * var(--u)) calc(36 * var(--u));
  }

  h2,
  p {
    margin: 0;
  }

  h2 {
    display: -webkit-box;
    overflow: hidden;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    font-size: calc(34 * var(--u));
    font-weight: 700;
    line-height: 1.18;
    overflow-wrap: anywhere;
  }

  .large h2 {
    padding-bottom: 0.1em; /* or the cut would clip descenders */
    font-family: var(--display);
    font-size: calc(76 * var(--u));
    font-weight: var(--display-weight);
    letter-spacing: var(--display-space);
    line-height: 1.04;
    text-transform: var(--display-case);
  }

  p {
    overflow: hidden;
    font-size: calc(28 * var(--u));
    font-weight: 500;
    line-height: 1.32;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .large .words p {
    font-size: calc(34 * var(--u));
  }

  .watched {
    height: calc(8 * var(--u));
    margin-top: calc(12 * var(--u));
    border-radius: calc(4 * var(--u));
    background: color-mix(in oklab, currentColor 30%, transparent);
    overflow: hidden;
  }

  .large .watched {
    max-width: calc(420 * var(--u));
  }

  .watched i {
    display: block;
    height: 100%;
    background: currentColor;
    transform: scaleX(var(--done));
    transform-origin: left;
  }

  .hints {
    margin-top: calc(20 * var(--u));
  }

  .large:not(.focused) .hints {
    opacity: 0.6;
  }
</style>
