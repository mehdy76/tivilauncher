// The bar of the volume is a window of its own, over the applications: the page tells it
// what the theme that shows looks like.

export type Colour = [red: number, green: number, blue: number];

/** Mirrors volumebar.Look. */
export interface VolumeLook {
  ground: Colour;
  ink: Colour;
  accent: Colour;
  /** Of the corners, on a screen 1080 pixels high. */
  panelRound: number;
  trackRound: number;
  font: string;
}

/** The fonts of the themes that Windows has; the others come with the page. */
const fonts = ["Tahoma", "Bahnschrift"];

/** Reads the theme once it is applied. */
export function volumeLook(): VolumeLook {
  const probe = document.createElement("div");
  probe.style.cssText = "position: absolute; visibility: hidden; width: calc(100 * var(--u)); font-family: var(--font)";
  document.body.append(probe);
  const style = getComputedStyle(probe);
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = 1;
  const context = canvas.getContext("2d", { willReadFrequently: true })!;
  const colour = (name: string): Colour => {
    probe.style.color = `var(${name})`;
    context.fillStyle = style.color;
    context.fillRect(0, 0, 1, 1);
    const [red, green, blue] = context.getImageData(0, 0, 1, 1).data;
    return [red!, green!, blue!];
  };
  const unit = parseFloat(style.width) / 100 || 1;
  const round = (name: string): number => {
    probe.style.borderTopLeftRadius = `var(${name})`;
    return parseFloat(style.borderTopLeftRadius) / unit || 0;
  };
  const look: VolumeLook = {
    ground: colour("--ground"), ink: colour("--ink"), accent: colour("--halo"),
    panelRound: round("--round-panel"), trackRound: round("--round-pill"),
    font: fonts.find((font) => style.fontFamily.replaceAll('"', "").startsWith(font)) ?? "Segoe UI",
  };
  probe.remove();
  return look;
}
