<script lang="ts">
  import { pageHeight, panelRoom } from "../scale.svelte";
  import type { ListView } from "../types";
  import Help from "./Help.svelte";
  import Rows from "./Rows.svelte";
  import Screen from "./Screen.svelte";

  let { view, open, clock, floating = false }: { view: ListView; open: boolean; clock: string; floating?: boolean } = $props();
</script>

<Screen {view} {open} {clock} {floating}>
  <div class={["list", { floating }]}><Rows rows={view.rows} focused={view.focused} height={floating ? panelRoom() : pageHeight() - 230} /></div>
  {#if view.help}<Help text={view.help} alert={view.alert} />{/if}
</Screen>

<style>
  .list {
    position: absolute;
    inset: calc(180 * var(--u)) calc(24 * var(--u)) auto;
  }

  .floating {
    inset: calc(164 * var(--u)) 0 auto;
  }
</style>
