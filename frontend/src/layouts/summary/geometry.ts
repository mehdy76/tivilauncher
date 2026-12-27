import { fitHeight, fitWidth } from "../../scale.svelte";
import type { Room } from "../mosaic/geometry";

/** In pixels of the 1080p page. */
export const itemHeight = 90;

/** Of what the list opens, up to the margin. */
export const bodyWidth = (): number => fitWidth() - 632 - 96;

/** What the application in a corner leaves: under it, or above it. */
export function space({ place, aside }: Room): { top: number; height: number } {
  const top = aside ? 446 : 178;
  return { top, height: (place === "raised" ? 640 : fitHeight() - 54) - top };
}

/** No room for a title over the choices. */
export const isTight = ({ place, aside }: Room): boolean => place === "raised" || aside !== "";

/** How far a list goes up, for the line after the focused one to stay in sight. */
export function listScroll(count: number, focused: number, step: number, height: number): { shift: number; below: boolean } {
  const end = Math.min(count, focused + 2) * step;
  const shift = Math.max(0, end - height);
  return { shift, below: count * step - shift > height + 1 };
}
