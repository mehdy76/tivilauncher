<script lang="ts">
  import Menu from "./Menu.svelte";
  import type { GamesPage } from "./page.svelte";
  import Table from "./Table.svelte";

  let { page, clock }: { page: GamesPage; clock: string; path: string } = $props();

  const table = $derived(page.open && page.table);
  const step = (ms: number) => page.step(ms);

  // For the phones.
  $effect(() => page.tell());
</script>

<Menu view={page.menu} open={page.open && !table} {clock} />
<Table view={table || undefined} game={page.game} open={Boolean(table)} {clock} step={page.playing ? step : undefined} ok={page.ok} back={page.back} />
