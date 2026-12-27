<script lang="ts">
  let { on }: { on: boolean } = $props();
</script>

<!-- Where the knob is tells, not only its colour. -->
<i class={{ on }} aria-hidden="true"></i>

<style>
  i {
    position: relative;
    flex: none;
    width: calc(96 * var(--u));
    height: calc(52 * var(--u));
    border-radius: var(--round-pill);
    box-shadow: inset 0 0 0 calc(4 * var(--u)) currentColor;
  }

  i::after {
    position: absolute;
    top: calc(12 * var(--u));
    left: calc(12 * var(--u));
    width: calc(28 * var(--u));
    height: calc(28 * var(--u));
    border-radius: 50%;
    background: currentColor;
    content: "";
    transition: transform var(--move);
  }

  i.on {
    background: currentColor;
  }

  /* The line around says its colour: that of the page, or of the focus. */
  i.on::after {
    background: var(--under, var(--ground));
    transform: translateX(calc(44 * var(--u)));
  }
</style>
