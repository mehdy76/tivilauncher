<script lang="ts">
  import { levelAt, type NoiseShowView } from "./noise";

  let { view }: { view: NoiseShowView | undefined } = $props();

  let stage = $state<HTMLElement>();
  /** The address of a picture that could not be read. */
  let broken = $state("");
  const levels = $derived(view?.levels);
  const bars = 24;

  // The picture follows the sound. Not through the state: it changes at every frame.
  $effect(() => {
    const element = stage;
    const heard = levels;
    if (!element || !heard) return;
    const start = performance.now();
    let frame = requestAnimationFrame(function draw(now) {
      const elapsed = now - start;
      element.style.setProperty("--loud", levelAt(heard, elapsed).toFixed(3));
      for (const [i, bar] of [...element.querySelectorAll<HTMLElement>(".bars i")].entries()) {
        // The middle is now, and both sides are what was just heard.
        const late = Math.abs(i - (bars - 1) / 2) * 35;
        bar.style.transform = `scaleY(${Math.max(0.06, elapsed < late ? 0 : levelAt(heard, elapsed - late)).toFixed(3)})`;
      }
      frame = requestAnimationFrame(draw);
    });
    return () => cancelAnimationFrame(frame);
  });
</script>

{#if view}
  <section bind:this={stage} role="status" style:--hue={view.hue}>
    <div class="glow"></div>
    <div class={["picture", view.move]}>
      <div class="beat">
        {#if view.image && view.image !== broken}<img src={view.image} alt={view.emoji} onerror={() => (broken = view.image)} />{:else}<span class="emoji">{view.emoji}</span>{/if}
      </div>
    </div>
    {#if view.word}<p class="word" style:--letters={Math.max(6, view.word.length)}>{view.word}</p>{/if}
    <div class="bars" aria-hidden="true">{#each { length: bars } as _, i (i)}<i></i>{/each}</div>
    <p class="title">{view.title}</p>
  </section>
{/if}

<style>
  /* Over the pages and the applications, under the microphone. */
  section {
    --loud: 0;
    position: absolute;
    inset: 0;
    z-index: 165;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: calc(28 * var(--u));
    overflow: hidden;
    color: white;
    animation: appear 220ms ease-out;
  }

  @keyframes appear {
    from {
      opacity: 0;
    }
  }

  .glow {
    position: absolute;
    inset: 0;
    background: radial-gradient(circle at 50% 42%, oklch(0.5 0.19 var(--hue) / 0.94), oklch(0.24 0.1 var(--hue) / 0.92) 46%, oklch(0.1 0.03 var(--hue) / 0.9));
  }

  .picture {
    position: relative;
  }

  .beat {
    transform: scale(calc(0.88 + 0.3 * var(--loud)));
  }

  img {
    display: block;
    width: calc(460 * var(--u));
    height: calc(460 * var(--u));
  }

  .emoji {
    display: block;
    font-size: calc(360 * var(--u));
    line-height: calc(460 * var(--u));
  }

  p {
    position: relative;
    margin: 0;
  }

  .word {
    max-width: 92%;
    font-size: min(calc(170 * var(--u)), calc(1700 * var(--u) / var(--letters)));
    font-weight: 800;
    line-height: 1;
    white-space: nowrap;
    color: oklch(0.96 0.12 calc(var(--hue) + 60));
    -webkit-text-stroke: calc(16 * var(--u)) oklch(0.18 0.06 var(--hue));
    paint-order: stroke fill;
    transform: rotate(-4deg) scale(calc(0.82 + 0.3 * var(--loud)));
  }

  .title {
    font-size: calc(40 * var(--u));
    font-weight: 600;
  }

  .bars {
    position: relative;
    display: flex;
    align-items: center;
    gap: calc(10 * var(--u));
    height: calc(90 * var(--u));
  }

  .bars i {
    width: calc(12 * var(--u));
    height: 100%;
    border-radius: calc(6 * var(--u));
    background: oklch(0.88 0.13 calc(var(--hue) + 60));
    transform: scaleY(0.06);
  }

  .bounce {
    animation: bounce 620ms cubic-bezier(0.3, 0, 0.6, 1) infinite alternate;
  }

  .shake {
    animation: shake 150ms linear infinite;
  }

  .pulse {
    animation: pulse 480ms ease-in-out infinite alternate;
  }

  .spin {
    animation: spin 1600ms linear infinite;
  }

  .cross {
    animation: cross 2400ms ease-in-out infinite alternate;
  }

  .float {
    animation: float 2200ms ease-in-out infinite alternate;
  }

  @keyframes bounce {
    from {
      transform: translateY(calc(18 * var(--u))) rotate(-3deg);
    }
    to {
      transform: translateY(calc(-44 * var(--u))) rotate(3deg);
    }
  }

  @keyframes shake {
    25% {
      transform: translate(calc(-12 * var(--u)), calc(6 * var(--u))) rotate(-2deg);
    }
    75% {
      transform: translate(calc(12 * var(--u)), calc(-6 * var(--u))) rotate(2deg);
    }
  }

  @keyframes pulse {
    to {
      transform: scale(1.14);
    }
  }

  @keyframes spin {
    to {
      transform: rotate(1turn);
    }
  }

  @keyframes cross {
    from {
      transform: translateX(calc(-560 * var(--u)));
    }
    to {
      transform: translateX(calc(560 * var(--u)));
    }
  }

  @keyframes float {
    from {
      transform: translate(calc(-60 * var(--u)), calc(20 * var(--u))) rotate(-6deg);
    }
    to {
      transform: translate(calc(60 * var(--u)), calc(-30 * var(--u))) rotate(6deg);
    }
  }
</style>
