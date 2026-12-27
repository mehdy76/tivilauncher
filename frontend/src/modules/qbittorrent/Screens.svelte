<script lang="ts">
  import Keyboard from "../../screens/Keyboard.svelte";
  import Details from "./Details.svelte";
  import Downloads from "./Downloads.svelte";
  import type { QBittorrentPage } from "./page.svelte";
  import Setup from "./Setup.svelte";

  let { page, clock, path }: { page: QBittorrentPage; clock: string; path: string } = $props();

  // Kept until something changes: a list of 200 is not to be built for each of its rows.
  const view = $derived(page.view);
  const details = $derived(page.screen === "qbittorrent" ? page.details : undefined);
</script>

<Downloads {view} open={page.screen === "qbittorrent"} {clock} />
<Details view={details} />
<Setup view={{ ...page.form, path }} open={page.screen === "qbittorrent-setup" && !page.typing} {clock} />
<Keyboard view={{ ...page.keyboard, path }} open={page.typing} {clock} />
