<script lang="ts">
  import { untrack } from "svelte";
  import Keyboard from "../../screens/Keyboard.svelte";
  import Settings from "../../screens/Settings.svelte";
  import Browse from "./Browse.svelte";
  import Detail from "./Detail.svelte";
  import type { SeerrPage } from "./page.svelte";

  let { page, clock, path }: { page: SeerrPage; clock: string; path: string } = $props();

  const refreshEvery = 15_000;

  // Derived, not to start again with each snapshot.
  const live = $derived(page.live);
  $effect(() => {
    if (live) untrack(() => page.load());
  });
  const watching = $derived(page.watching);
  $effect(() => {
    if (!watching) return;
    const timer = setInterval(() => document.hidden || void page.refresh(), refreshEvery);
    return () => clearInterval(timer);
  });
</script>

<Browse view={page.view} open={page.screen === "seerr" && !page.typing} {clock} />
<Keyboard view={page.search} open={page.screen === "seerr" && page.typing} {clock} />
<Detail view={page.detail} open={page.detailOpen} {clock} />
<Settings view={page.seasons} open={page.seasonsOpen} {clock} floating />
<Settings view={page.qualityList} open={page.qualitiesOpen} {clock} floating />
<Settings view={{ ...page.server.menu, path }} open={page.screen === "seerrserver" && !page.typing} {clock} />
<Keyboard view={{ ...page.server.keyboard, path }} open={page.screen === "seerrserver" && page.typing} {clock} />
