<script lang="ts">
  import { motionReduced } from "../motion.svelte";
  import { modules } from "../modules";
  import type { SaverData } from "./idle";
  import { drawnNames, type Drawn } from "./options";
  import SaverBox from "./SaverBox.svelte";

  // A saver in a tile of the settings, which takes the width it is given. Only the
  // focused one is live.
  let { value, live = false, data }: { value: string; live?: boolean; data?: SaverData } = $props();

  const still = $derived(motionReduced());

  const sample: SaverData = {
    apps: [
      { id: "youtube", name: "YouTube", icon: "youtube", image: "", hue: 25 },
      { id: "jellyfin", name: "Jellyfin", icon: "jellyfin", image: "", hue: 295 },
      { id: "twitch", name: "Twitch", icon: "twitch", image: "", hue: 325 },
      ...modules.map(({ id, hue }) => ({ id, name: id, icon: id, image: "", hue })),
    ],
    time: "21:30",
    date: "",
    temperature: "",
    photos: [],
  };
  const drawn = $derived(drawnNames.find((name): name is Drawn => name === value));
</script>

<div class="tile">
  {#if drawn}
    <SaverBox name={drawn} data={data ?? sample} motion={live && !still ? "move" : "frozen"} />
  {:else}
    <!-- "dim" and "off" leave the page: lines of it, darkened or not. -->
    <div class={["page", { dim: value === "dim" }]}><i></i><i></i><i></i></div>
  {/if}
</div>

<style>
  .tile {
    overflow: hidden;
    /* As high as the other previews of the settings. */
    height: calc(164 * var(--u));
    border-radius: var(--round-tile);
    box-shadow: 0 0 0 calc(3 * var(--u)) color-mix(in oklab, var(--ink) 16%, transparent);
  }

  .page {
    display: flex;
    gap: 5%;
    box-sizing: border-box;
    height: 100%;
    padding: 12% 8%;
    background: #000;
  }

  .dim {
    opacity: 0.25;
  }

  i {
    flex: 1;
    border-radius: var(--round-tile);
    background: oklch(0.45 0.09 25);
  }

  i:nth-child(2) {
    background: oklch(0.45 0.09 295);
  }

  i:nth-child(3) {
    background: oklch(0.45 0.09 200);
  }
</style>
