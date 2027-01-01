<script lang="ts">
  import type { Colour, Game, Pen } from "./play/game";

  let { game, step }: { game: Game; /** Before each picture. Without it, the game stands still. */ step?: (ms: number) => void } = $props();

  let canvas: HTMLCanvasElement;
  let width = $state(0);
  let height = $state(0);

  const names: Colour[] = ["ink", "soft", "ground", 0, 1, 2, 3, 4, 5];
  const from = ["--ink", "--ink-soft", "--ground", "--metric-cpu", "--metric-memory", "--metric-gpu", "--metric-network-second", "--metric-network", "--metric-disk"];

  function draw(colours: Map<Colour, string>, font: string): void {
    const ctx = canvas.getContext("2d");
    if (!ctx || !canvas.width) return;
    const scale = Math.min(canvas.width / game.width, canvas.height / game.height);
    ctx.setTransform(1, 0, 0, 1, 0, 0);
    ctx.clearRect(0, 0, canvas.width, canvas.height);
    ctx.setTransform(scale, 0, 0, scale, (canvas.width - game.width * scale) / 2, (canvas.height - game.height * scale) / 2);
    const paint = (colour: Colour, alpha: number) => {
      ctx.globalAlpha = alpha;
      ctx.fillStyle = colours.get(colour)!;
    };
    const pen: Pen = {
      box(x, y, w, h, colour, { round = 0, alpha = 1 } = {}) {
        paint(colour, alpha);
        ctx.beginPath();
        ctx.roundRect(x, y, w, h, round);
        ctx.fill();
      },
      disc(x, y, radius, colour, alpha = 1) {
        paint(colour, alpha);
        ctx.beginPath();
        ctx.arc(x, y, radius, 0, 2 * Math.PI);
        ctx.fill();
      },
      text(words, x, y, size, colour) {
        paint(colour, 1);
        // Letters smaller than a pixel would all be the same.
        ctx.save();
        ctx.translate(x, y);
        ctx.scale(size / 100, size / 100);
        ctx.font = `800 100px ${font}`;
        ctx.textAlign = "center";
        ctx.textBaseline = "middle";
        ctx.fillText(words, 0, 0);
        ctx.restore();
      },
    };
    game.draw(pen);
  }

  function look(): [Map<Colour, string>, string] {
    const style = getComputedStyle(canvas);
    return [new Map(names.map((name, i) => [name, style.getPropertyValue(from[i]!).trim()])), style.fontFamily];
  }

  $effect(() => {
    canvas.width = Math.round(width * devicePixelRatio);
    canvas.height = Math.round(height * devicePixelRatio);
    draw(...look());
    if (!step) {
      const themes = new MutationObserver(() => draw(...look()));
      themes.observe(document.documentElement, { attributes: true });
      return () => themes.disconnect();
    }
    const advance = step;
    let [colours, font] = look();
    let pictures = 0;
    let last = performance.now();
    let request = requestAnimationFrame(function next(now) {
      request = requestAnimationFrame(next);
      advance(Math.max(0, now - last));
      last = now;
      if (++pictures % 60 === 0) [colours, font] = look(); // the theme changes with the evening
      draw(colours, font);
    });
    return () => cancelAnimationFrame(request);
  });
</script>

<div bind:clientWidth={width} bind:clientHeight={height}><canvas bind:this={canvas}></canvas></div>

<style>
  div {
    position: absolute;
    inset: 0;
  }

  canvas {
    display: block;
    width: 100%;
    height: 100%;
  }
</style>
