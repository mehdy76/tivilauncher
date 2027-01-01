<script lang="ts">
  import Keyboard from "../../screens/Keyboard.svelte";
  import Setup from "../qbittorrent/Setup.svelte";
  import Car from "./Car.svelte";
  import type { TeslaPage } from "./page.svelte";

  let { page, clock, path }: { page: TeslaPage; clock: string; path: string } = $props();
</script>

<Car view={page.view} open={page.screen === "tesla"} {clock} />
<Setup view={{ ...page.setup, path }} open={page.screen === "teslasetup" && !page.typing} {clock} />
<Keyboard view={{ ...page.keyboard, path }} open={page.typing} {clock} />
