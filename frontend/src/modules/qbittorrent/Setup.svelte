<script lang="ts">
  import Help from "../../screens/Help.svelte";
  import Rows from "../../screens/Rows.svelte";
  import Screen from "../../screens/Screen.svelte";
  import type { ListView } from "../../types";

  let { view, open, clock }: { view: ListView & { tip: string }; open: boolean; clock: string } = $props();
</script>

<Screen {view} {open} {clock} full>
  <div class="list"><Rows rows={view.rows} focused={view.focused} height={460} /></div>
  <p>{view.tip}</p>
  <div class="help"><Help text={view.help} alert={view.alert} /></div>
</Screen>

<style>
  .list {
    position: absolute;
    inset: calc(180 * var(--u)) calc(24 * var(--u)) auto;
  }

  /* It keeps to the sides of a panel, which are narrower. */
  .help {
    position: absolute;
    inset: 0 calc(24 * var(--u));
    pointer-events: none;
  }

  p {
    position: absolute;
    inset: calc(670 * var(--u)) auto auto calc(96 * var(--u));
    width: calc(1240 * var(--u));
    margin: 0;
    color: var(--ink-soft);
    font-size: calc(32 * var(--u));
    line-height: 1.4;
    text-wrap: pretty;
  }
</style>
