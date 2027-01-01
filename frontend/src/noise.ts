import type { Messages } from "./i18n";
import { assistantLanguages } from "./screens/assistant";
import type { Snapshot } from "./types";
import type { VoiceView } from "./view";

export interface NoiseShowView {
  title: string;
  word: string;
  emoji: string;
  image: string;
  move: string;
  hue: number;
  levels: number[];
}

/** How many levels there are for a second; mirrors noise.Steps. */
export const levelsPerSecond = 20;

/** What moves while the noise is heard. */
export function buildNoise({ noise, menu }: Snapshot): NoiseShowView | undefined {
  if (noise.status !== "playing" || menu.open) return undefined;
  const { title, word, emoji, image, move, hue, levels } = noise;
  return { title, word, emoji, image, move, hue, levels: levels ?? [] };
}

/** The noise is being made, or cannot be. */
export function buildNoiseNotice({ noise, ui }: Snapshot, t: Messages): VoiceView | undefined {
  const notice = (title: string, text: string, busy = false): VoiceView => ({
    title, text, busy, level: 0, quiet: !busy, actions: [{ button: t.back, label: busy ? t.cancel : t.voice.close }],
  });
  if (noise.status === "making") return notice(noise.asked ? t.noise.making : t.noise.again, noise.asked, true);
  if (noise.status !== "failed") return undefined;
  if (noise.code === "none") return notice(t.noise.none, t.noise.noneHelp);
  const { problems } = (assistantLanguages[ui.language] ?? assistantLanguages["fr"])!;
  const { title, text } = (problems[noise.code as keyof typeof problems] ?? problems.failed)("", "Groq");
  return notice(title, text);
}

/** How loud the noise is, some milliseconds after its start. */
export function levelAt(levels: number[], elapsed: number): number {
  const place = Math.max(0, (elapsed / 1000) * levelsPerSecond);
  const from = Math.floor(place);
  const [a, b] = [levels[from] ?? 0, levels[from + 1] ?? 0];
  return a + (b - a) * (place - from);
}
