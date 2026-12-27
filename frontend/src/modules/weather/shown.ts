/** What the home screen can tell of the weather, besides the temperature. */
export const shownNames = ["city", "range", "wind", "rain", "feels", "uv", "air"] as const;
export type ShownName = (typeof shownNames)[number];
