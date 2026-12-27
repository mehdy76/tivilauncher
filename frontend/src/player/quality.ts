/** What Twitch says of a quality. "auto" is in its list too. */
export interface TwitchQuality {
  name: string;
  group: string;
  height: number;
  framerate: number;
}

/** What the user chooses among: "auto", "best", or a number of lines. */
export type Quality = "auto" | "best" | number;

export interface QualityOffer {
  quality: Quality;
  /** As "1080p60". Empty for "auto". */
  name: string;
}

/** The picture as the channel sends it, that Twitch does not convert. */
const source = "chunked";

function usable(list: unknown): TwitchQuality[] {
  if (!Array.isArray(list)) return [];
  return list
    .filter((one): one is TwitchQuality => typeof one?.group === "string" && one.group !== "auto" && one.height > 0)
    .sort((a, b) => Number(b.group === source) - Number(a.group === source) || b.height - a.height || b.framerate - a.framerate);
}

/** From the best to the lowest, one for each number of lines. */
export function offers(list: unknown): QualityOffer[] {
  const found = usable(list);
  const once = found.filter(({ height }, i) => found.findIndex((other) => other.height === height) === i);
  if (once.length === 0) return [];
  return [
    { quality: "auto", name: "" },
    ...once.map(({ height, framerate }, i): QualityOffer => ({ quality: i === 0 ? "best" : height, name: `${height}p${framerate > 31 ? Math.round(framerate) : ""}` })),
  ];
}

/** The name that Twitch knows it by. Not all channels have the same: the nearest one below, else the lowest. */
export function groupFor(list: unknown, quality: Quality): string {
  const found = usable(list);
  if (quality === "auto" || found.length === 0) return "auto";
  if (quality === "best") return found[0]!.group;
  return (found.filter(({ height }) => height <= quality).sort((a, b) => b.height - a.height)[0] ?? found.at(-1)!).group;
}

export function readQuality(value: unknown): Quality {
  if (value === "best") return "best";
  return typeof value === "number" && Number.isInteger(value) && value > 0 ? value : "auto";
}
