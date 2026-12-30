import { hue as weatherHue } from "../modules/weather/weather";
import type { Row, Snapshot } from "../types";
import type { Setting } from "./build";

/** Stroked on a 24 x 24 grid, with the hues of the applications. */
const drawn: Partial<Record<Setting["id"], { hue: number; path: string }>> = {
  repair: { hue: 25, path: "M12 4 2.500 20h19Z M12 10v5 M12 17.500v.1" },
  restart: { hue: 60, path: "M19.500 12a7.500 7.500 0 1 1-2.400-5.500 M20 3.500V8h-4.500" },
  wifi: { hue: 235, path: "M2.500 9.500a14 14 0 0 1 19 0 M5.700 13a9.200 9.200 0 0 1 12.600 0 M8.900 16.400a4.600 4.600 0 0 1 6.200 0 M12 19.900v.1" },
  bluetooth: { hue: 260, path: "m6.500 7.500 11 9L12 21V3l5.500 4.500-11 9" },
  ethernet: { hue: 160, path: "M4 4h16v13h-4v3H8v-3H4Z M8 8v3 M12 8v3 M16 8v3" },
  phone: { hue: 135, path: "M7 2.500h10v19H7Z M10.500 18.500h3" },
  "page-general": { hue: 285, path: "M4 7h8 M16 7h4 M4 17h3 M11 17h9 M14 4.500v5 M9 14.500v5" },
  "page-display": { hue: 60, path: "M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8Z M12 2.500v2 M12 19.500v2 M2.500 12h2 M19.500 12h2 M5.300 5.300l1.400 1.400 M17.300 17.300l1.400 1.400 M5.300 18.700l1.400-1.400 M17.300 6.700l1.400-1.400" },
  "page-home": { hue: 340, path: "M4 4h6.500v6.500H4Z M13.500 4H20v6.500h-6.500Z M4 13.500h6.500V20H4Z M13.500 13.500H20V20h-6.500Z" },
  "page-saver": { hue: 265, path: "M20 14.500A8.500 8.500 0 0 1 9.500 4 8.500 8.500 0 1 0 20 14.500Z" },
  "page-cast": { hue: 190, path: "M3 8V5h18v14h-6 M3 11.500a7.500 7.500 0 0 1 7.500 7.500 M3 15.300a3.700 3.700 0 0 1 3.700 3.700 M3 18.900v.1" },
  "page-assistant": { hue: 165, path: "M12 14.500a3.500 3.500 0 0 0 3.500-3.500V6.500a3.500 3.500 0 0 0-7 0V11a3.500 3.500 0 0 0 3.500 3.500Z M5 11a7 7 0 0 0 14 0 M12 18v3" },
};

/** Those that look like the application that they are about: its drawing, and its usual hue. */
const ofApps: Partial<Record<Setting["id"], [string, number]>> = {
  "page-youtube": ["youtube", 25], "page-twitch": ["twitch", 325], "page-jellyfin": ["jellyfin", 295], "page-weather": ["weather", weatherHue],
  feeds: ["news", 100], "page-browser": ["browser", 200], photos: ["photos", 60], "page-files": ["files", 135],
};

/** That of a line of the first list. The user may have changed the colour of an application. */
export function iconOf(setting: Setting, { apps }: Snapshot): Pick<Row, "icon"> {
  const path = drawn[setting.id];
  if (path) return { icon: path };
  const [name, hue] = "words" in setting ? [setting.app, setting.hue] : (ofApps[setting.id] ?? []);
  return name === undefined ? {} : { icon: { name, hue: apps?.find(({ icon }) => icon === name)?.hue ?? hue! } };
}
