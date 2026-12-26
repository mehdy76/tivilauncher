<script lang="ts">
  import type { Hint } from "./types";

  let { action }: { action: Hint } = $props();
</script>

<span class="hint" data-button={action.button}><kbd>{action.button}</kbd>{action.label}</span>

<style>
  .hint {
    display: inline-flex;
    align-items: center;
    gap: calc(20 * var(--u));
    font-size: calc(38 * var(--u));
    font-weight: 600;
  }

  kbd {
    padding: calc(9 * var(--u)) calc(22 * var(--u));
    border-radius: calc(999 * var(--u));
    background: var(--key);
    color: var(--key-ink);
    font: inherit;
    font-size: calc(30 * var(--u));
    font-weight: 750;
    line-height: 1.2;
  }
</style>
