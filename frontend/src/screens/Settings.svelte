<script lang="ts">
  import { pageHeight, panelRoom } from "../scale.svelte";
  import type { ListView } from "../types";
  import Help from "./Help.svelte";
  import Rows from "./Rows.svelte";
  import Screen from "./Screen.svelte";

  let { view, open, clock, floating = false }: { view: ListView; open: boolean; clock: string; floating?: boolean } = $props();
</script>

<Screen {view} {open} {clock} {floating}>
  <div class={["list", { floating }]}><Rows rows={view.rows} focused={view.focused} height={floating ? panelRoom() : pageHeight() - 320} /></div>
  {#if view.help}<div class={{ help: !floating }}><Help text={view.help} alert={view.alert} /></div>{/if}
</Screen>

<style>
  .list {
    position: absolute;
    inset: calc(180 * var(--u)) calc(24 * var(--u)) auto;
  }

  /* On a whole page, the sides are wider. */
  .help {
    position: absolute;
    inset: 0 calc(24 * var(--u));
    pointer-events: none;
  }

  .floating {
    inset: calc(164 * var(--u)) 0 auto;
  }
</style>
