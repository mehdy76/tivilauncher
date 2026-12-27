<script lang="ts">
  import Keyboard from "../../screens/Keyboard.svelte";
  import Settings from "../../screens/Settings.svelte";
  import type { WeatherPage } from "./page.svelte";
  import Weather from "./Weather.svelte";

  let { page, clock, path }: { page: WeatherPage; clock: string; path: string } = $props();
</script>

<Weather view={page.view} open={page.screen === "weather"} {clock} />
<Settings view={{ ...page.towns, path }} open={page.screen === "city" && !page.typing} {clock} />
<Keyboard view={{ ...page.keyboard, path }} open={page.screen === "city" && page.typing} {clock} />
