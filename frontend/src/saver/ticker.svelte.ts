/** "move" is the normal pace, "fade" the pace of still pictures, "frozen" a picture. */
export type Motion = "move" | "fade" | "frozen";

/** The picture that a preview shows: long enough for everything to be in sight. */
const frozenAt = 7;
const every = { move: 33, fade: 100 };

/** Seconds since the component appeared. Its timer ends with it. */
export function ticker(motion: () => Motion): { readonly t: number } {
  let t = $state(motion() === "frozen" ? frozenAt : 0);
  $effect(() => {
    const pace = motion();
    if (pace === "frozen") return;
    const from = performance.now();
    const timer = setInterval(() => (t = (performance.now() - from) / 1000), every[pace]);
    return () => clearInterval(timer);
  });
  return {
    get t() {
      return t;
    },
  };
}
