<script lang="ts">
  import LineIcon from "../../LineIcon.svelte";
  import type { Mark } from "./seerr";

  let { mark }: { mark: Mark } = $props();
</script>

<span><i><LineIcon path={mark.sign} /></i>{mark.word}</span>

<style>
  span {
    display: inline-flex;
    align-items: center;
    gap: 0.35em;
    font-weight: 650;
    white-space: nowrap;
  }

  i {
    flex: none;
    width: 1.1em;
    height: 1.1em;
  }

  i :global(svg) {
    stroke-width: 2.4;
  }
</style>
