<script lang="ts">
  import Keyboard from "../../screens/Keyboard.svelte";
  import Door from "./Door.svelte";
  import Folder from "./Folder.svelte";
  import type { FilesPage } from "./page.svelte";
  import Start from "./Start.svelte";

  let { page, clock }: { page: FilesPage; clock: string; path: string } = $props();

  // Derived values, for a new snapshot not to start the waits again.
  const showing = $derived(page.showing);
  $effect(() => {
    if (showing) return page.watch();
  });
  const slides = $derived(page.slides);
  $effect(() => {
    if (!page.playing) return;
    if (slides) return page.run();
    page.pause();
  });
  const uncovered = $derived(page.uncovered);
  $effect(() => {
    if (uncovered) void page.cover();
  });

  const folder = $derived(page.folder);
</script>

<Start view={page.first} open={page.open && !folder} {clock} />
<Folder view={folder} open={page.open && Boolean(folder) && !page.typing} {clock} />
<Keyboard view={page.keyboard} open={page.open && page.typing} {clock} />
<Door view={page.open ? page.door : undefined} />
