<script lang="ts">
  import type { Rect } from "./geometry";
  import type { ChatMessage } from "./irc";

  let { messages, note, rect, text, ground, over, tuning }: {
    messages: ChatMessage[];
    /** Said instead of the messages. */
    note: string;
    rect: Rect;
    text: number;
    ground: number;
    over: boolean;
    /** Being moved by the user. */
    tuning: boolean;
  } = $props();
</script>

<!-- The newest at the bottom; what does not fit leaves by the top. -->
<section
  class={{ over, tuning }}
  style:left="{rect.x * 100}%"
  style:top="{rect.y * 100}%"
  style:width="{rect.width * 100}%"
  style:height="{rect.height * 100}%"
  style:--text={text}
  style:--behind={ground}
>
  <ul>
    {#each messages as { id, name, color, pieces, action } (id)}
      <li>
        <b style:--color={color || undefined}>{name}</b>{action ? " " : " : "}{#each pieces as piece, i (i)}{#if "image" in piece}<img src={piece.image} alt={piece.text} />{:else}{piece.text}{/if}{/each}
      </li>
    {:else}
      <li class="note">{note}</li>
    {/each}
  </ul>
</section>

<style>
  section {
    position: absolute;
    display: flex;
    flex-direction: column;
    justify-content: flex-end;
    box-sizing: border-box;
    overflow: hidden;
    padding: calc(20 * var(--u)) calc(24 * var(--u));
    background: var(--ground);
    color: var(--ink);
  }

  .over {
    border-radius: calc(24 * var(--u));
    background: oklch(0 0 0 / var(--behind));
    /* Readable on any picture, even without anything behind the text. */
    text-shadow: 0 0 calc(4 * var(--u)) black, 0 calc(2 * var(--u)) calc(6 * var(--u)) black;
  }

  .tuning {
    outline: calc(5 * var(--u)) solid var(--ink);
    outline-offset: calc(-5 * var(--u));
  }

  ul {
    display: grid;
    gap: calc(12 * var(--u));
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    font-size: calc(var(--text) * var(--u));
    font-weight: 500;
    line-height: 1.3;
    overflow-wrap: anywhere;
  }

  b {
    /* Some choose black: only the hue is theirs. */
    color: oklch(from var(--color, #b9a3ff) max(l, 0.74) c h);
    font-weight: 700;
  }

  img {
    height: 1.35em;
    margin: -0.1em 0.08em;
    vertical-align: middle;
  }

  .note {
    color: var(--ink-soft);
  }
</style>
