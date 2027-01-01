import type { NoiseSnapshot } from "./types";

export const silence = (): NoiseSnapshot => ({ status: "", code: "", asked: "", title: "", word: "", emoji: "", image: "", move: "", hue: 0, levels: null });

const samples: Record<string, Partial<NoiseSnapshot>> = {
  cow: { title: "Vache", word: "MEUUUH", emoji: "🐮", image: "https://fonts.gstatic.com/s/e/notoemoji/latest/1f42e/512.webp", move: "bounce", hue: 130 },
  laser: { title: "Pistolet laser", word: "PIOU PIOU", emoji: "🛸", image: "https://fonts.gstatic.com/s/e/notoemoji/latest/1f6f8/512.webp", move: "cross", hue: 280 },
  plain: { title: "Porte qui grince", word: "CRIIIIC", emoji: "🚪", image: "", move: "shake", hue: 30 },
};

const wait = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

/** What the launcher does, without any sound. */
export async function simulatedNoise(asked: string, which: string, show: (noise: NoiseSnapshot) => void): Promise<void> {
  show({ ...silence(), status: "making", asked });
  await wait(1200);
  const sample = samples[which || "cow"];
  if (!sample) show({ ...silence(), status: "failed", code: which, asked });
  else {
    const levels = Array.from({ length: 80 }, (_, i) => Math.round(100 * Math.sin((Math.PI * i) / 80) * (0.6 + 0.4 * Math.sin(i))) / 100);
    show({ ...silence(), status: "playing", asked, ...sample, levels });
  }
  await wait(sample ? 4700 : 6000);
  show(silence());
}
